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

// ReplyRepository performs one live reply mutation against an explicit channel message reference.
type ReplyRepository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	FetchMessage(ctx context.Context, selector ChannelSelector, messageID string) (SourceMessage, error)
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
		sanitizeHumanLine(result.Message.MessageID),
		sanitizeHumanLine(channelLabel),
	); err != nil {
		return err
	}
	if err := renderMultilineField(w, "text", result.Text); err != nil {
		return err
	}
	if result.Preview {
		if _, err := fmt.Fprintln(w, "No remote mutation performed."); err != nil {
			return err
		}
	}
	if result.Reply == nil {
		return nil
	}

	_, err := fmt.Fprintf(
		w,
		"Reply: id=%s channelId=%s channelName=%s threadRootMessageId=%s\n",
		sanitizeHumanLine(result.Reply.MessageID),
		sanitizeHumanLine(result.Reply.ChannelID),
		sanitizeHumanLine(result.Reply.ChannelName),
		sanitizeHumanLine(result.Reply.ThreadRootMessageID),
	)
	return err
}

// ReplyService validates one explicit channel message reference and optionally posts a reply.
type ReplyService struct {
	Repository ReplyRepository
}

// Reply executes one preview or live reply request.
func (service ReplyService) Reply(ctx context.Context, request ReplyRequest) (ReplyResult, error) {
	if err := request.Channel.Validate(); err != nil {
		return ReplyResult{}, err
	}
	if strings.TrimSpace(request.MessageID) == "" {
		return ReplyResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{
				"messageId": "",
				"channelId": strings.TrimSpace(request.Channel.ChannelID),
				"channel":   strings.TrimSpace(request.Channel.ChannelName),
			},
		)
	}
	if service.Repository == nil {
		return ReplyResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "reply repository is required")
	}
	text, err := PrepareAuthoredText(request.Text, "reply text is required")
	if err != nil {
		return ReplyResult{}, err
	}
	resolution, messageRef, err := ResolveCanonicalMessageReference(ctx, service.Repository, request.MessageID, request.Channel, "reply requires an explicit channel message reference")
	if err != nil {
		return ReplyResult{}, err
	}
	actedOnMessageRef := messageRef
	if threadRootID := strings.TrimSpace(messageRef.ThreadRootMessageID); threadRootID != "" {
		_, actedOnMessageRef, err = ResolveCanonicalMessageReference(ctx, service.Repository, threadRootID, request.Channel, "reply requires an explicit channel message reference")
		if err != nil {
			return ReplyResult{}, err
		}
		resolution.MessageRef = &actedOnMessageRef
	}

	result := ReplyResult{
		Preview:    request.Preview,
		Resolution: resolution,
		Message:    actedOnMessageRef,
		Text:       text,
	}
	if request.Preview {
		return result, nil
	}
	targetMessage, err := service.Repository.FetchMessage(ctx, canonicalResolvedChannelSelector(discovery.Conversation{
		ChannelID:   actedOnMessageRef.ChannelID,
		ChannelName: actedOnMessageRef.ChannelName,
	}), actedOnMessageRef.MessageID)
	if err != nil {
		return ReplyResult{}, MapMissingMessageReferenceError(err, actedOnMessageRef.MessageID)
	}
	switch fetchedMessageID := strings.TrimSpace(targetMessage.ID); {
	case fetchedMessageID == "":
		return ReplyResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message is missing a message ID"),
			map[string]any{"messageId": actedOnMessageRef.MessageID},
		)
	case fetchedMessageID != actedOnMessageRef.MessageID:
		return ReplyResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message id did not match the requested message"),
			map[string]any{"messageId": actedOnMessageRef.MessageID, "fetchedMessageId": fetchedMessageID},
		)
	}
	if err := EnsureMessageBelongsToChannel(targetMessage.ChannelID, actedOnMessageRef.ChannelID, actedOnMessageRef.MessageID); err != nil {
		return ReplyResult{}, err
	}

	sendRef := actedOnMessageRef
	replyMessage, err := service.Repository.SendReply(ctx, sendRef, text)
	if err != nil {
		return ReplyResult{}, err
	}

	replyMessageID := strings.TrimSpace(replyMessage.ID)
	replyChannelID := strings.TrimSpace(replyMessage.ChannelID)
	if replyChannelID != "" && replyChannelID != actedOnMessageRef.ChannelID {
		return ReplyResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "reply send returned a different channel than requested"),
			map[string]any{"channelId": actedOnMessageRef.ChannelID, "returnedChannelId": replyChannelID, "messageId": replyMessageID},
		)
	}
	if replyMessageID == "" {
		return ReplyResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "reply send response omitted reply message id"),
			map[string]any{"threadRootMessageId": sendRef.MessageID},
		)
	}
	expectedThreadRootID := sendRef.MessageID
	if replyMessageID == strings.TrimSpace(messageRef.MessageID) || replyMessageID == expectedThreadRootID {
		return ReplyResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "reply send response did not return a new reply message"),
			map[string]any{"messageId": replyMessageID, "threadRootMessageId": expectedThreadRootID},
		)
	}
	threadRootID := firstNonEmpty(
		mapString(replyMessage.ThreadReplyInfo, "threadRootId"),
		mapString(replyMessage.ThreadReplyInfo, "threadRootMessageId"),
	)
	if threadRootID == "" {
		threadRootID = expectedThreadRootID
	}
	if threadRootID != expectedThreadRootID {
		return ReplyResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "reply send response referenced a different thread root"),
			map[string]any{"messageId": replyMessageID, "threadRootMessageId": expectedThreadRootID, "fetchedThreadRootMessageId": threadRootID},
		)
	}
	result.Reply = &targeting.MessageReference{
		MessageID:           replyMessageID,
		ConversationKind:    "thread_reply",
		ChannelID:           firstNonEmpty(actedOnMessageRef.ChannelID, replyChannelID),
		ChannelName:         actedOnMessageRef.ChannelName,
		ThreadRootMessageID: threadRootID,
	}

	return result, nil
}
