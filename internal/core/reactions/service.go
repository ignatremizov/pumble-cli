package reactions

import (
	"context"
	"fmt"
	"io"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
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
		actionLabel = "Preview"
	}

	channelLabel := result.Message.ChannelName
	if channelLabel == "" {
		channelLabel = result.Message.ChannelID
	}

	if _, err := fmt.Fprintf(
		w,
		"%s reaction %s on message=%s channel=%s\n",
		actionLabel,
		result.Emoji,
		result.Message.MessageID,
		channelLabel,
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
	resolution, messageRef, err := resolveMessageReference(request.MessageID, request.ChannelID, request.ChannelName)
	if err != nil {
		return MutationResult{}, err
	}

	emoji := strings.TrimSpace(request.Emoji)
	if emoji == "" {
		return MutationResult{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "reaction emoji is required")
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
	if service.Repository == nil {
		return MutationResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "reaction repository is required")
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

func resolveMessageReference(messageID, channelID, channelName string) (targeting.ResolutionResult, targeting.MessageReference, error) {
	resolution := targeting.Parser{}.ParseMessageReference(messageID, channelID, channelName)
	if resolution.Status != targeting.StatusResolved || resolution.MessageRef == nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction requires an explicit channel message reference"),
			map[string]any{
				"messageId": strings.TrimSpace(messageID),
				"channelId": strings.TrimSpace(channelID),
				"channel":   strings.TrimSpace(channelName),
			},
		)
	}
	return resolution, *resolution.MessageRef, nil
}
