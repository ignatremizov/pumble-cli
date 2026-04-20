package reactions

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// Action identifies one reaction mutation type.
type Action string

const (
	// ActionAdd adds one reaction to one selected message.
	ActionAdd Action = "add"
	// ActionRemove removes one reaction from one selected message.
	ActionRemove Action = "remove"
)

// MutationRequest captures one explicit reaction mutation request.
type MutationRequest struct {
	Action      Action `json:"action"`
	MessageID   string `json:"messageId"`
	ChannelID   string `json:"channelId,omitempty"`
	ChannelName string `json:"channelName,omitempty"`
	Emoji       string `json:"emoji"`
	Preview     bool   `json:"preview"`
}

// MutationResult reports one previewed or live reaction mutation outcome.
type MutationResult struct {
	Preview    bool                       `json:"preview"`
	Action     Action                     `json:"action"`
	Resolution targeting.ResolutionResult `json:"resolution"`
	Message    targeting.MessageReference `json:"message"`
	Emoji      string                     `json:"emoji"`
}

// RenderHuman renders one reaction mutation result.
func (result MutationResult) RenderHuman(w io.Writer) error {
	actionLabel := "Added"
	if result.Action == ActionRemove {
		actionLabel = "Removed"
	}
	if result.Preview {
		actionLabel = "Preview " + string(result.Action)
	}

	channelLabel := result.Message.ChannelName
	if channelLabel == "" {
		channelLabel = result.Message.ChannelID
	}

	if _, err := fmt.Fprintf(
		w,
		"%s reaction %s on message=%s channel=%s\n",
		actionLabel,
		sanitizeHumanLine(result.Emoji),
		sanitizeHumanLine(result.Message.MessageID),
		sanitizeHumanLine(channelLabel),
	); err != nil {
		return err
	}
	if result.Preview {
		_, err := fmt.Fprintln(w, "No remote mutation performed.")
		return err
	}
	return nil
}

// Repository performs live reaction mutations against one explicit message reference.
type Repository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	FetchMessage(ctx context.Context, selector messaging.ChannelSelector, messageID string) (messaging.SourceMessage, error)
	AddReaction(ctx context.Context, messageRef targeting.MessageReference, emoji string) error
	RemoveReaction(ctx context.Context, messageRef targeting.MessageReference, emoji string) error
}

// Service validates one explicit message reference and optionally mutates reactions.
type Service struct {
	Repository Repository
}

// Add previews or performs one reaction-add action.
func (service Service) Add(ctx context.Context, request MutationRequest) (MutationResult, error) {
	request.Action = ActionAdd
	return service.apply(ctx, request)
}

// Remove previews or performs one reaction-removal action.
func (service Service) Remove(ctx context.Context, request MutationRequest) (MutationResult, error) {
	request.Action = ActionRemove
	return service.apply(ctx, request)
}

func (service Service) apply(ctx context.Context, request MutationRequest) (MutationResult, error) {
	channelID := strings.TrimSpace(request.ChannelID)
	channelName := strings.TrimSpace(request.ChannelName)
	switch {
	case channelID == "" && channelName == "":
		return MutationResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required"),
			map[string]any{"selectors": []string{"channelId", "channelName"}},
		)
	case channelID != "" && channelName != "":
		return MutationResult{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --channel-id or --channel-name")
	}
	if strings.TrimSpace(request.MessageID) == "" {
		return MutationResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction requires an explicit channel message reference"),
			map[string]any{"messageId": "", "channelId": channelID, "channel": channelName},
		)
	}
	if service.Repository == nil {
		return MutationResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "reaction repository is required")
	}
	emoji := strings.TrimSpace(request.Emoji)
	if emoji == "" {
		return MutationResult{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "reaction emoji is required")
	}
	resolution, messageRef, err := resolveCanonicalMessageReference(ctx, service.Repository, request.MessageID, request.ChannelID, request.ChannelName)
	if err != nil {
		return MutationResult{}, err
	}

	result := MutationResult{
		Preview:    request.Preview,
		Action:     request.Action,
		Resolution: resolution,
		Message:    messageRef,
		Emoji:      emoji,
	}
	if request.Preview {
		return result, nil
	}

	switch request.Action {
	case ActionAdd:
		if err := service.Repository.AddReaction(ctx, messageRef, emoji); err != nil {
			return MutationResult{}, err
		}
	case ActionRemove:
		if err := service.Repository.RemoveReaction(ctx, messageRef, emoji); err != nil {
			return MutationResult{}, err
		}
	default:
		return MutationResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "reaction action is invalid"),
			map[string]any{"action": string(request.Action)},
		)
	}

	return result, nil
}

func resolveCanonicalMessageReference(
	ctx context.Context,
	repository Repository,
	messageID, channelID, channelName string,
) (targeting.ResolutionResult, targeting.MessageReference, error) {
	channelID = strings.TrimSpace(channelID)
	channelName = strings.TrimSpace(channelName)
	switch {
	case channelID == "" && channelName == "":
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required"),
			map[string]any{"selectors": []string{"channelId", "channelName"}},
		)
	case channelID != "" && channelName != "":
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --channel-id or --channel-name")
	}

	trimmedMessageID := strings.TrimSpace(messageID)
	if trimmedMessageID == "" {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction requires an explicit channel message reference"),
			map[string]any{"messageId": "", "channelId": channelID, "channel": channelName},
		)
	}

	channel, err := repository.GetChannel(ctx, channelID, channelName)
	if err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, err
	}
	resolvedChannelID := strings.TrimSpace(channel.ChannelID)
	resolvedChannelName := strings.TrimSpace(channel.ChannelName)
	if resolvedChannelID == "" {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel is missing a stable channel ID")
	}
	if channel.Kind != discovery.ConversationKindChannel {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction requires an explicit channel message reference"),
			map[string]any{"messageId": trimmedMessageID, "channelId": channelID, "channel": channelName, "kind": string(channel.Kind)},
		)
	}
	if channelID != "" && resolvedChannelID != channelID {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction requires an explicit channel message reference"),
			map[string]any{"messageId": trimmedMessageID, "channelId": channelID, "channel": channelName},
		)
	}
	if channelName != "" && resolvedChannelName != channelName {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction requires an explicit channel message reference"),
			map[string]any{"messageId": trimmedMessageID, "channelId": channelID, "channel": channelName},
		)
	}

	resolution := targeting.Parser{}.ParseMessageReference(trimmedMessageID, resolvedChannelID, resolvedChannelName)
	if resolution.Status != targeting.StatusResolved || resolution.MessageRef == nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction requires an explicit channel message reference"),
			map[string]any{"messageId": trimmedMessageID, "channelId": resolvedChannelID, "channel": resolvedChannelName},
		)
	}
	selector := messaging.ChannelSelector{ChannelName: resolvedChannelName}
	if resolvedChannelID != "" {
		selector = messaging.ChannelSelector{ChannelID: resolvedChannelID}
	}
	sourceMessage, err := repository.FetchMessage(ctx, selector, trimmedMessageID)
	if err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, messaging.MapMissingMessageReferenceError(err, trimmedMessageID)
	}
	messageRef, err := messaging.ShapeResolvedMessageReference(trimmedMessageID, sourceMessage, channel)
	if err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, err
	}
	resolution.MessageRef = &messageRef
	return resolution, messageRef, nil
}

func sanitizeHumanLine(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			builder.WriteByte(' ')
		case r < 0x20 || r == 0x7f:
			builder.WriteByte(' ')
		default:
			builder.WriteRune(r)
		}
	}
	return builder.String()
}
