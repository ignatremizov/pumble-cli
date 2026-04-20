package messaging

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// EditRequest captures one explicit message-edit request.
type EditRequest struct {
	Channel   ChannelSelector `json:"channel"`
	MessageID string          `json:"messageId"`
	Text      string          `json:"text"`
	Preview   bool            `json:"preview"`
}

// EditResult reports one previewed or live message-edit outcome.
type EditResult struct {
	Preview    bool                       `json:"preview"`
	Resolution targeting.ResolutionResult `json:"resolution"`
	Message    targeting.MessageReference `json:"message"`
	Text       string                     `json:"text"`
}

// RenderHuman renders one edit preview or success result.
func (result EditResult) RenderHuman(w io.Writer) error {
	modeLabel := mutationActionLabel(result.Preview, "Edited")
	channelLabel := result.Message.ChannelName
	if channelLabel == "" {
		channelLabel = result.Message.ChannelID
	}
	if _, err := fmt.Fprintf(
		w,
		"%s message=%s channel=%s\n",
		modeLabel,
		sanitizeHumanLine(result.Message.MessageID),
		sanitizeHumanLine(channelLabel),
	); err != nil {
		return err
	}
	if err := renderMultilineField(w, "text", result.Text); err != nil {
		return err
	}
	if result.Preview {
		_, err := fmt.Fprintln(w, "No remote mutation performed.")
		return err
	}
	return nil
}

// EditRepository resolves visible channels and performs one live message edit.
type EditRepository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	FetchMessage(ctx context.Context, selector ChannelSelector, messageID string) (SourceMessage, error)
	EditMessage(ctx context.Context, messageRef targeting.MessageReference, text string) error
}

// EditService validates one explicit channel message reference and optionally edits it.
type EditService struct {
	Repository EditRepository
}

// Edit previews or performs one explicit message edit.
func (service EditService) Edit(ctx context.Context, request EditRequest) (EditResult, error) {
	if service.Repository == nil {
		return EditResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "edit repository is required")
	}
	text, err := PrepareAuthoredText(request.Text, "replacement message text is required")
	if err != nil {
		return EditResult{}, err
	}
	resolution, messageRef, err := ResolveCanonicalMessageReference(ctx, service.Repository, request.MessageID, request.Channel, "edit requires an explicit channel message reference")
	if err != nil {
		return EditResult{}, err
	}

	result := EditResult{
		Preview:    request.Preview,
		Resolution: resolution,
		Message:    messageRef,
		Text:       text,
	}
	if request.Preview {
		return result, nil
	}
	if err := service.Repository.EditMessage(ctx, messageRef, text); err != nil {
		return EditResult{}, err
	}
	return result, nil
}

// ResolveCanonicalMessageReference resolves one explicit channel-scoped message reference through a canonical visible channel selector.
func ResolveCanonicalMessageReference(ctx context.Context, repository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	FetchMessage(ctx context.Context, selector ChannelSelector, messageID string) (SourceMessage, error)
}, messageID string, channel ChannelSelector, failureMessage string) (targeting.ResolutionResult, targeting.MessageReference, error) {
	if err := channel.Validate(); err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, err
	}
	trimmedMessageID := strings.TrimSpace(messageID)
	if trimmedMessageID == "" {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, failureMessage),
			map[string]any{
				"messageId": "",
				"channelId": strings.TrimSpace(channel.ChannelID),
				"channel":   strings.TrimSpace(channel.ChannelName),
			},
		)
	}

	resolvedChannel, err := repository.GetChannel(ctx, channel.ChannelID, channel.ChannelName)
	if err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, MapMissingChannelMessageReferenceError(err, channel, trimmedMessageID, failureMessage)
	}
	resolvedChannelID := strings.TrimSpace(resolvedChannel.ChannelID)
	resolvedChannelName := strings.TrimSpace(resolvedChannel.ChannelName)
	if resolvedChannelID == "" {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel is missing a stable channel ID")
	}
	if resolvedChannel.Kind != discovery.ConversationKindChannel {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, failureMessage),
			map[string]any{
				"messageId":      trimmedMessageID,
				"kind":           string(resolvedChannel.Kind),
				"conversationId": strings.TrimSpace(resolvedChannel.ConversationID),
			},
		)
	}
	resolutionInput := targeting.ResolutionResult{
		Input:     firstNonEmpty(strings.TrimSpace(channel.ChannelID), strings.TrimSpace(channel.ChannelName)),
		InputKind: "channelName",
	}
	if strings.TrimSpace(channel.ChannelID) != "" {
		resolutionInput.InputKind = "channelId"
	}
	if err := ensureResolutionMatchesSelector(resolutionInput, resolvedChannel); err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, err
	}

	resolution := targeting.Parser{}.ParseMessageReference(trimmedMessageID, resolvedChannelID, resolvedChannelName)
	if resolution.Status != targeting.StatusResolved || resolution.MessageRef == nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, failureMessage),
			map[string]any{
				"messageId": trimmedMessageID,
				"channelId": resolvedChannelID,
				"channel":   resolvedChannelName,
			},
		)
	}
	sourceMessage, err := repository.FetchMessage(ctx, canonicalResolvedChannelSelector(resolvedChannel), trimmedMessageID)
	if err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, MapMissingMessageReferenceError(err, trimmedMessageID)
	}
	messageRef, err := ShapeResolvedMessageReference(trimmedMessageID, sourceMessage, resolvedChannel)
	if err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, err
	}
	resolution.MessageRef = &messageRef
	return resolution, messageRef, nil
}

// MapMissingMessageReferenceError normalizes fetch-message 404s into actionable resolution failures.
func MapMissingMessageReferenceError(err error, messageID string) error {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr == nil {
		return err
	}
	if appErr.Code == coreerrors.CodeRemoteFailure {
		if status, ok := appErr.Details["status"].(float64); ok && int(status) == 404 {
			return coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "message reference is invalid"),
				map[string]any{"messageId": strings.TrimSpace(messageID)},
			)
		}
		if status, ok := appErr.Details["status"].(int); ok && status == 404 {
			return coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "message reference is invalid"),
				map[string]any{"messageId": strings.TrimSpace(messageID)},
			)
		}
	}
	return err
}

// MapMissingChannelMessageReferenceError normalizes channel-lookup 404s into actionable resolution failures for explicit channel message references.
func MapMissingChannelMessageReferenceError(err error, channel ChannelSelector, messageID, failureMessage string) error {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr == nil {
		return err
	}
	if appErr.Code != coreerrors.CodeRemoteFailure {
		return err
	}
	status := 0
	switch typed := appErr.Details["status"].(type) {
	case int:
		status = typed
	case float64:
		status = int(typed)
	}
	if status != 404 {
		return err
	}
	details := map[string]any{"messageId": strings.TrimSpace(messageID)}
	if channelID := strings.TrimSpace(channel.ChannelID); channelID != "" {
		details["channelId"] = channelID
	}
	if channelName := strings.TrimSpace(channel.ChannelName); channelName != "" {
		details["channel"] = channelName
	}
	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, failureMessage),
		details,
	)
}

// ShapeResolvedMessageReference builds one canonical message reference from the explicit message id plus fetched payload metadata.
func ShapeResolvedMessageReference(explicitMessageID string, message SourceMessage, channel discovery.Conversation) (targeting.MessageReference, error) {
	explicitMessageID = strings.TrimSpace(explicitMessageID)
	fetchedMessageID := strings.TrimSpace(message.ID)
	switch {
	case explicitMessageID == "":
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "message reference is missing a canonical message id")
	case fetchedMessageID == "":
		return targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message is missing a message ID"),
			map[string]any{"messageId": explicitMessageID},
		)
	case fetchedMessageID != "" && fetchedMessageID != explicitMessageID:
		return targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message id did not match the requested message"),
			map[string]any{"messageId": explicitMessageID, "fetchedMessageId": fetchedMessageID},
		)
	}
	if err := EnsureMessageBelongsToChannel(message.ChannelID, channel.ChannelID, explicitMessageID); err != nil {
		return targeting.MessageReference{}, err
	}
	messageRef := targeting.MessageReference{
		MessageID:        explicitMessageID,
		ConversationKind: "channel",
		ChannelID:        strings.TrimSpace(channel.ChannelID),
		ChannelName:      strings.TrimSpace(channel.ChannelName),
		AuthorUserID:     strings.TrimSpace(message.Author),
		SentAt:           parseMessageTime(message.Timestamp, message.TimestampMilli),
	}
	if threadRootID := firstNonEmpty(
		mapString(message.ThreadReplyInfo, "threadRootId"),
		mapString(message.ThreadReplyInfo, "threadRootMessageId"),
	); threadRootID != "" {
		messageRef.ConversationKind = "thread_reply"
		messageRef.ThreadRootMessageID = threadRootID
	}
	return messageRef, nil
}
