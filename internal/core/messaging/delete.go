package messaging

import (
	"context"
	"fmt"
	"io"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// DeleteRequest captures one explicit message-delete request.
type DeleteRequest struct {
	Channel   ChannelSelector `json:"channel"`
	MessageID string          `json:"messageId"`
	Preview   bool            `json:"preview"`
}

// DeleteResult reports one previewed or live message-delete outcome.
type DeleteResult struct {
	Preview    bool                       `json:"preview"`
	Resolution targeting.ResolutionResult `json:"resolution"`
	Message    targeting.MessageReference `json:"message"`
}

// RenderHuman renders one delete preview or success result.
func (result DeleteResult) RenderHuman(w io.Writer) error {
	modeLabel := mutationActionLabel(result.Preview, "Deleted")
	if result.Preview {
		modeLabel = "Preview delete"
	}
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
	if result.Preview {
		_, err := fmt.Fprintln(w, "No remote mutation performed.")
		return err
	}
	return nil
}

// DeleteRepository resolves visible channels and performs one live message delete.
type DeleteRepository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	FetchMessage(ctx context.Context, selector ChannelSelector, messageID string) (SourceMessage, error)
	DeleteMessage(ctx context.Context, messageRef targeting.MessageReference) error
}

// DeleteService validates one explicit channel message reference and optionally deletes it.
type DeleteService struct {
	Repository DeleteRepository
}

// Delete previews or performs one explicit message delete.
func (service DeleteService) Delete(ctx context.Context, request DeleteRequest) (DeleteResult, error) {
	if service.Repository == nil {
		return DeleteResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "delete repository is required")
	}
	resolution, messageRef, err := ResolveCanonicalMessageReference(ctx, service.Repository, request.MessageID, request.Channel, "delete requires an explicit channel message reference")
	if err != nil {
		return DeleteResult{}, err
	}

	result := DeleteResult{
		Preview:    request.Preview,
		Resolution: resolution,
		Message:    messageRef,
	}
	if request.Preview {
		return result, nil
	}
	if err := service.Repository.DeleteMessage(ctx, messageRef); err != nil {
		return DeleteResult{}, err
	}
	return result, nil
}
