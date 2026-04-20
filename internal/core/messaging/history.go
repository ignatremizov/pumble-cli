package messaging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ChannelSelector identifies one channel by ID or exact name.
type ChannelSelector struct {
	ChannelID   string `json:"channelId,omitempty"`
	ChannelName string `json:"channelName,omitempty"`
}

// Validate reports whether exactly one channel selector was provided.
func (selector ChannelSelector) Validate() error {
	channelID := strings.TrimSpace(selector.ChannelID)
	channelName := strings.TrimSpace(selector.ChannelName)

	switch {
	case channelID == "" && channelName == "":
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required"),
			map[string]any{"selectors": []string{"channelId", "channelName"}},
		)
	case channelID != "" && channelName != "":
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --channel-id or --channel-name"),
			map[string]any{"channelId": channelID, "channelName": channelName},
		)
	default:
		if channelID != "" {
			parsed := (targeting.Parser{}).ParseTarget(channelID)
			if parsed.Status != targeting.StatusResolved || parsed.InputKind != "channelId" || parsed.Selected.Kind != targeting.TargetChannel {
				return coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
					map[string]any{"channelId": channelID},
				)
			}
		}
		return nil
	}
}

// CanonicalValue returns the stable identifier to send upstream.
func (selector ChannelSelector) CanonicalValue() string {
	if channelID := strings.TrimSpace(selector.ChannelID); channelID != "" {
		return channelID
	}
	return strings.TrimSpace(selector.ChannelName)
}

func canonicalResolvedChannelSelector(channel discovery.Conversation) ChannelSelector {
	if channelID := strings.TrimSpace(channel.ChannelID); channelID != "" {
		return ChannelSelector{ChannelID: channelID}
	}
	return ChannelSelector{ChannelName: strings.TrimSpace(channel.ChannelName)}
}

func resolvedChannelSelector(channel discovery.Conversation) (ChannelSelector, error) {
	if channel.Kind != discovery.ConversationKindChannel {
		return ChannelSelector{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "history/search require a resolved channel"),
			map[string]any{
				"kind":           string(channel.Kind),
				"conversationId": strings.TrimSpace(channel.ConversationID),
			},
		)
	}
	if channelID := strings.TrimSpace(channel.ChannelID); channelID != "" {
		return ChannelSelector{ChannelID: channelID}, nil
	}
	return ChannelSelector{}, coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel is missing a stable channel ID"),
		map[string]any{
			"kind":           string(channel.Kind),
			"conversationId": strings.TrimSpace(channel.ConversationID),
			"channel":        strings.TrimSpace(channel.ChannelName),
		},
	)
}

// ChannelContext is one resolved channel reference used by history and search.
type ChannelContext struct {
	ChannelID   string `json:"channelId,omitempty"`
	ChannelName string `json:"channelName,omitempty"`
}

// HistoryRequest captures one channel-history request.
type HistoryRequest struct {
	Channel ChannelSelector
	Limit   int
}

// HistoryResult is the channel-history success payload.
type HistoryResult struct {
	Channel         ChannelContext     `json:"channel"`
	Messages        []InspectedMessage `json:"messages"`
	VisibilityScope string             `json:"visibilityScope"`
}

// RenderHuman renders one history result.
func (result HistoryResult) RenderHuman(w io.Writer) error {
	channelLabel := result.Channel.ChannelName
	if channelLabel == "" {
		channelLabel = result.Channel.ChannelID
	}
	if _, err := fmt.Fprintf(w, "Channel history for %s:\n", sanitizeHumanLine(channelLabel)); err != nil {
		return err
	}
	for _, message := range result.Messages {
		if err := RenderInspectedMessage(w, message); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "Visibility scope: %s\n", sanitizeHumanLine(result.VisibilityScope))
	return err
}

// HistoryRepository resolves channels and lists their visible messages.
type HistoryRepository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	ListChannelMessages(ctx context.Context, selector ChannelSelector, limit int) ([]SourceMessage, error)
}

// UserDirectory resolves author display metadata for visible users.
type UserDirectory interface {
	ListUsers(ctx context.Context) ([]discovery.User, error)
}

// HistoryService returns channel history with explicit message references.
type HistoryService struct {
	Repository HistoryRepository
	Users      UserDirectory
}

// History fetches recent visible messages for one selected channel.
func (service HistoryService) History(ctx context.Context, request HistoryRequest) (HistoryResult, error) {
	if err := request.Channel.Validate(); err != nil {
		return HistoryResult{}, err
	}

	limit := request.Limit
	if limit <= 0 {
		return HistoryResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "history limit must be greater than zero"),
			map[string]any{"limit": limit},
		)
	}
	if service.Repository == nil {
		return HistoryResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "history repository is required")
	}

	channel, err := service.Repository.GetChannel(ctx, request.Channel.ChannelID, request.Channel.ChannelName)
	if err != nil {
		return HistoryResult{}, mapExactChannelLookupError(err, request.Channel)
	}
	if err := ensureChannelSelectorMatchesExact(request.Channel, channel, "history/search require a resolved channel"); err != nil {
		return HistoryResult{}, err
	}
	resolvedSelector, err := resolvedChannelSelector(channel)
	if err != nil {
		return HistoryResult{}, err
	}
	rawMessages, err := service.Repository.ListChannelMessages(ctx, resolvedSelector, limit)
	if err != nil {
		return HistoryResult{}, err
	}

	authorDisplays, err := service.authorDisplayIndex(ctx)
	if err != nil {
		return HistoryResult{}, err
	}

	channelContext := ChannelContext{
		ChannelID:   firstNonEmpty(channel.ChannelID, request.Channel.ChannelID),
		ChannelName: firstNonEmpty(channel.ChannelName, request.Channel.ChannelName),
	}
	messages := make([]InspectedMessage, 0, len(rawMessages))
	for _, rawMessage := range rawMessages {
		if strings.TrimSpace(rawMessage.ID) == "" {
			return HistoryResult{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message is missing a message ID")
		}
		if err := EnsureMessageBelongsToChannel(rawMessage.ChannelID, channel.ChannelID, rawMessage.ID); err != nil {
			return HistoryResult{}, err
		}
		messages = append(messages, ShapeInspectedMessage(rawMessage, channelContext, authorDisplays[rawMessage.Author]))
	}

	return HistoryResult{
		Channel:         channelContext,
		Messages:        messages,
		VisibilityScope: discoveryVisibleScope,
	}, nil
}

func mapExactChannelLookupError(err error, selector ChannelSelector) error {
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

	details := map[string]any{}
	if channelID := strings.TrimSpace(selector.ChannelID); channelID != "" {
		details["channelId"] = channelID
	}
	if channelName := strings.TrimSpace(selector.ChannelName); channelName != "" {
		details["channel"] = channelName
	}
	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "history/search require a resolved channel"),
		details,
	)
}

func (service HistoryService) authorDisplayIndex(ctx context.Context) (map[string]string, error) {
	if service.Users == nil {
		return map[string]string{}, nil
	}

	users, err := service.Users.ListUsers(ctx)
	if err != nil {
		if isContextCancellation(ctx, err) {
			return nil, err
		}
		return map[string]string{}, nil
	}

	index := make(map[string]string, len(users))
	for _, user := range users {
		if user.ID == "" {
			continue
		}
		index[user.ID] = user.DisplayLabel()
	}
	return index, nil
}

func isContextCancellation(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	if ctx != nil && ctx.Err() != nil {
		return true
	}
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

const discoveryVisibleScope = "visible subset only"

func ensureChannelSelectorMatchesExact(selector ChannelSelector, channel discovery.Conversation, failureMessage string) error {
	switch {
	case strings.TrimSpace(selector.ChannelID) != "" && strings.TrimSpace(channel.ChannelID) != strings.TrimSpace(selector.ChannelID):
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, failureMessage),
			map[string]any{"channelId": strings.TrimSpace(selector.ChannelID)},
		)
	case strings.TrimSpace(selector.ChannelName) != "" && strings.TrimSpace(channel.ChannelName) != strings.TrimSpace(selector.ChannelName):
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, failureMessage),
			map[string]any{"channel": strings.TrimSpace(selector.ChannelName)},
		)
	default:
		return nil
	}
}

// EnsureMessageBelongsToChannel rejects fetched message payloads that point at a different channel than the selected one.
func EnsureMessageBelongsToChannel(messageChannelID, channelID, messageID string) error {
	messageChannelID = strings.TrimSpace(messageChannelID)
	channelID = strings.TrimSpace(channelID)
	if channelID == "" {
		return nil
	}
	if messageChannelID == "" {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message is missing channel context"),
			map[string]any{"messageId": strings.TrimSpace(messageID), "channelId": channelID},
		)
	}
	if messageChannelID == channelID {
		return nil
	}
	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message belongs to a different channel than the selected channel"),
		map[string]any{"messageId": strings.TrimSpace(messageID), "fetchedChannelId": messageChannelID, "channelId": channelID},
	)
}
