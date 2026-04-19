package messaging

import (
	"context"
	"fmt"
	"io"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ReplyRepository performs one live reply mutation against an explicit channel message reference.
type ReplyRepository interface {
	SendReply(ctx context.Context, messageRef targeting.MessageReference, text string) (SourceMessage, error)
}

// ReplyRequest captures one explicit channel-reply request.
type ReplyRequest struct {
	Channel   ChannelSelector `json:"channel"`
	MessageID string          `json:"messageId"`
	Text      string          `json:"text"`
	Preview   bool            `json:"preview"`
}

// ReplyResult reports one previewed or live reply outcome.
type ReplyResult struct {
	Preview    bool                        `json:"preview"`
	Resolution targeting.ResolutionResult  `json:"resolution"`
	Message    targeting.MessageReference  `json:"message"`
	Text       string                      `json:"text"`
	Reply      *targeting.MessageReference `json:"reply,omitempty"`
}

// RenderHuman renders one reply preview or success result.
func (result ReplyResult) RenderHuman(w io.Writer) error {
	modeLabel := mutationActionLabel(result.Preview, "Sent")

	channelLabel := result.Message.ChannelName
	if channelLabel == "" {
		channelLabel = result.Message.ChannelID
	}

	if _, err := fmt.Fprintf(
		w,
		"%s reply to message=%s channel=%s\n",
		modeLabel,
		result.Message.MessageID,
		channelLabel,
	); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Text: %s\n", result.Text); err != nil {
		return err
	}
	if result.Reply == nil {
		return nil
	}

	_, err := fmt.Fprintf(
		w,
		"Reply: id=%s channelId=%s channelName=%s threadRootMessageId=%s\n",
		result.Reply.MessageID,
		result.Reply.ChannelID,
		result.Reply.ChannelName,
		result.Reply.ThreadRootMessageID,
	)
	return err
}

// ReplyService validates one explicit channel message reference and optionally posts a reply.
type ReplyService struct {
	Repository ReplyRepository
}

// Reply executes one preview or live reply request.
func (service ReplyService) Reply(ctx context.Context, request ReplyRequest) (ReplyResult, error) {
	resolution, messageRef, err := resolveReplyMessageReference(request.MessageID, request.Channel)
	if err != nil {
		return ReplyResult{}, err
	}

	text, err := PrepareAuthoredText(request.Text, "reply text is required")
	if err != nil {
		return ReplyResult{}, err
	}

	result := ReplyResult{
		Preview:    request.Preview,
		Resolution: resolution,
		Message:    messageRef,
		Text:       text,
	}
	if request.Preview {
		return result, nil
	}

	if service.Repository == nil {
		return ReplyResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "reply repository is required")
	}

	replyMessage, err := service.Repository.SendReply(ctx, messageRef, text)
	if err != nil {
		return ReplyResult{}, err
	}

	replyMessageID := strings.TrimSpace(replyMessage.ID)
	if replyMessageID != "" {
		result.Reply = &targeting.MessageReference{
			MessageID:           replyMessageID,
			ConversationKind:    "thread_reply",
			ChannelID:           firstNonEmpty(messageRef.ChannelID, strings.TrimSpace(replyMessage.ChannelID)),
			ChannelName:         messageRef.ChannelName,
			ThreadRootMessageID: messageRef.MessageID,
		}
	}

	return result, nil
}

func resolveReplyMessageReference(messageID string, channel ChannelSelector) (targeting.ResolutionResult, targeting.MessageReference, error) {
	if err := channel.Validate(); err != nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, err
	}

	resolution := targeting.Parser{}.ParseMessageReference(messageID, channel.ChannelID, channel.ChannelName)
	if resolution.Status != targeting.StatusResolved || resolution.MessageRef == nil {
		return targeting.ResolutionResult{}, targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{
				"messageId": strings.TrimSpace(messageID),
				"channelId": strings.TrimSpace(channel.ChannelID),
				"channel":   strings.TrimSpace(channel.ChannelName),
			},
		)
	}

	return resolution, *resolution.MessageRef, nil
}
