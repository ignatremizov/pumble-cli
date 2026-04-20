package messaging_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type stubReplyRepository struct {
	channel         discovery.Conversation
	getChannelCalls int
	fetchCalls      int
	sendCalls       int
	lastMessageRef  targeting.MessageReference
	lastText        string
	sendResult      messaging.SourceMessage
	fetchResult     messaging.SourceMessage
	fetchResults    map[string]messaging.SourceMessage
	sendErr         error
	fetchErr        error
}

func (repository *stubReplyRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	repository.getChannelCalls++
	if repository.channel.ChannelID == "" && repository.channel.ChannelName == "" {
		return discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot"}, nil
	}
	return repository.channel, nil
}

func (repository *stubReplyRepository) FetchMessage(_ context.Context, selector messaging.ChannelSelector, messageID string) (messaging.SourceMessage, error) {
	repository.fetchCalls++
	if repository.fetchErr != nil {
		return messaging.SourceMessage{}, repository.fetchErr
	}
	if repository.fetchResults != nil {
		if result, ok := repository.fetchResults[messageID]; ok {
			return result, nil
		}
	}
	if repository.fetchResult.ID != "" || repository.fetchResult.ThreadReplyInfo != nil {
		return repository.fetchResult, nil
	}
	return messaging.SourceMessage{ID: messageID, ChannelID: selector.ChannelID}, nil
}

func (repository *stubReplyRepository) SendReply(_ context.Context, messageRef targeting.MessageReference, text string) (messaging.SourceMessage, error) {
	repository.sendCalls++
	repository.lastMessageRef = messageRef
	repository.lastText = text
	if repository.sendErr != nil {
		return messaging.SourceMessage{}, repository.sendErr
	}
	return repository.sendResult, nil
}

func TestReplyServicePreviewReturnsExplicitMessageReferenceWithoutSending(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		channel: discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot"},
	}
	service := messaging.ReplyService{Repository: repository}

	result, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelName: "bot"},
		MessageID: "m_root",
		Text:      "@channel deploy complete",
		Preview:   true,
	})
	if err != nil {
		t.Fatalf("Reply() error = %v", err)
	}
	if repository.sendCalls != 0 {
		t.Fatalf("SendReply() calls = %d, want 0 in preview", repository.sendCalls)
	}
	if repository.fetchCalls != 1 {
		t.Fatalf("FetchMessage() calls = %d, want 1 in preview", repository.fetchCalls)
	}
	if !result.Preview {
		t.Fatal("result.Preview = false, want true")
	}
	if result.Resolution.ResolutionSource != targeting.SourceExplicit {
		t.Fatalf("resolution source = %q, want %q", result.Resolution.ResolutionSource, targeting.SourceExplicit)
	}
	if result.Message.MessageID != "m_root" || result.Message.ChannelID != "c_123" || result.Message.ChannelName != "bot" {
		t.Fatalf("message = %#v, want explicit message reference", result.Message)
	}
	if result.Text != "@channel deploy complete" {
		t.Fatalf("text = %q, want authored text preserved", result.Text)
	}
	if result.Reply != nil {
		t.Fatalf("reply = %#v, want nil in preview", result.Reply)
	}
}

func TestReplyServiceLiveSendReturnsCreatedReplyReference(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		sendResult: messaging.SourceMessage{ID: "m_reply", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
	}
	service := messaging.ReplyService{Repository: repository}

	result, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Text:      "thread follow-up",
	})
	if err != nil {
		t.Fatalf("Reply() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendReply() calls = %d, want 1", repository.sendCalls)
	}
	if repository.lastMessageRef.MessageID != "m_root" || repository.lastMessageRef.ChannelID != "c_123" {
		t.Fatalf("lastMessageRef = %#v, want canonical message ref", repository.lastMessageRef)
	}
	if repository.lastText != "thread follow-up" {
		t.Fatalf("lastText = %q, want %q", repository.lastText, "thread follow-up")
	}
	if result.Reply == nil {
		t.Fatal("reply = nil, want created reply reference")
	}
	if result.Reply.MessageID != "m_reply" {
		t.Fatalf("reply.messageId = %q, want %q", result.Reply.MessageID, "m_reply")
	}
	if result.Reply.ConversationKind != "thread_reply" {
		t.Fatalf("reply.conversationKind = %q, want %q", result.Reply.ConversationKind, "thread_reply")
	}
	if result.Reply.ThreadRootMessageID != "m_root" {
		t.Fatalf("reply.threadRootMessageId = %q, want %q", result.Reply.ThreadRootMessageID, "m_root")
	}
}

func TestReplyServiceLiveSendPreservesExistingThreadRootWhenTargetIsReply(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		sendResult: messaging.SourceMessage{ID: "m_reply", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
		fetchResults: map[string]messaging.SourceMessage{
			"m_child": {ID: "m_child", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
			"m_root":  {ID: "m_root", ChannelID: "c_123"},
		},
	}
	service := messaging.ReplyService{Repository: repository}

	result, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_child",
		Text:      "reply to reply",
	})
	if err != nil {
		t.Fatalf("Reply() error = %v", err)
	}
	if result.Reply == nil {
		t.Fatal("reply = nil, want created reply reference")
	}
	if result.Message.MessageID != "m_root" {
		t.Fatalf("message.messageId = %q, want acted-on thread root %q", result.Message.MessageID, "m_root")
	}
	if result.Reply.ThreadRootMessageID != "m_root" {
		t.Fatalf("reply.threadRootMessageId = %q, want %q", result.Reply.ThreadRootMessageID, "m_root")
	}
	if repository.lastMessageRef.MessageID != "m_root" {
		t.Fatalf("send.messageId = %q, want canonical thread root %q", repository.lastMessageRef.MessageID, "m_root")
	}
}

func TestReplyServicePreviewNormalizesReplyTargetToThreadRoot(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		fetchResults: map[string]messaging.SourceMessage{
			"m_child": {ID: "m_child", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
			"m_root":  {ID: "m_root", ChannelID: "c_123"},
		},
	}
	service := messaging.ReplyService{Repository: repository}

	result, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_child",
		Text:      "reply to reply",
		Preview:   true,
	})
	if err != nil {
		t.Fatalf("Reply() error = %v", err)
	}
	if result.Message.MessageID != "m_root" {
		t.Fatalf("message.messageId = %q, want acted-on root %q", result.Message.MessageID, "m_root")
	}
	if repository.fetchCalls != 2 {
		t.Fatalf("FetchMessage() calls = %d, want 2 for reply root normalization", repository.fetchCalls)
	}
}

func TestReplyServiceRejectsMissingMessageReference(t *testing.T) {
	t.Parallel()

	service := messaging.ReplyService{}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Text:    "hello",
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want invalid message reference failure")
	}

	appErr := assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
	if got := appErr.Details["channel"]; got != "bot" {
		t.Fatalf("details.channel = %#v, want %q", got, "bot")
	}
}

func TestReplyServiceSurfacesRepositoryFailure(t *testing.T) {
	t.Parallel()

	service := messaging.ReplyService{
		Repository: &stubReplyRepository{
			sendErr: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "reply rejected"),
		},
	}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Text:      "hello",
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want repository failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func TestReplyServiceRejectsBlankTextBeforeRemoteResolution(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{}
	service := messaging.ReplyService{Repository: repository}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Text:      " \n\t ",
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want blank-text rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageConfig)
	if repository.getChannelCalls != 0 {
		t.Fatalf("GetChannel() calls = %d, want 0 before local validation failure", repository.getChannelCalls)
	}
}

func TestReplyServiceRejectsMismatchedResolvedChannel(t *testing.T) {
	t.Parallel()

	service := messaging.ReplyService{
		Repository: &stubReplyRepository{
			channel: discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_other", ChannelName: "other"},
		},
	}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Text:      "hello",
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want mismatched-channel rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestReplyServiceRejectsMissingTargetMessageBeforeMutation(t *testing.T) {
	t.Parallel()

	service := messaging.ReplyService{
		Repository: &stubReplyRepository{
			fetchErr: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "message not found"),
		},
	}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_missing",
		Text:      "hello",
		Preview:   true,
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want message lookup failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func TestReplyServiceRejectsReplyResponseThatReusesRootMessageID(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		sendResult: messaging.SourceMessage{ID: "m_root", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
	}
	service := messaging.ReplyService{Repository: repository}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Text:      "thread follow-up",
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want reused-root rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func TestReplyServiceRejectsReplyResponseThatReusesSelectedReplyID(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		sendResult: messaging.SourceMessage{ID: "m_child", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
		fetchResults: map[string]messaging.SourceMessage{
			"m_child": {ID: "m_child", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
			"m_root":  {ID: "m_root", ChannelID: "c_123"},
		},
	}
	service := messaging.ReplyService{Repository: repository}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_child",
		Text:      "reply to reply",
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want reused-selected-message rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func TestReplyServiceAcceptsMissingThreadMetadataWhenReplyIDIsNew(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		sendResult: messaging.SourceMessage{ID: "m_reply", ChannelID: "c_123"},
	}
	service := messaging.ReplyService{Repository: repository}

	result, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Text:      "thread follow-up",
	})
	if err != nil {
		t.Fatalf("Reply() error = %v", err)
	}
	if result.Reply == nil {
		t.Fatal("reply = nil, want created reply reference")
	}
	if result.Reply.ThreadRootMessageID != "m_root" {
		t.Fatalf("reply.threadRootMessageId = %q, want %q", result.Reply.ThreadRootMessageID, "m_root")
	}
}

func TestReplyServiceRejectsMissingCreatedReplyID(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		sendResult: messaging.SourceMessage{ID: "", ChannelID: "c_123"},
	}
	service := messaging.ReplyService{Repository: repository}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Text:      "thread follow-up",
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want missing-created-reply-id rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func TestReplyServiceNormalizesResolutionToThreadRootMessageReference(t *testing.T) {
	t.Parallel()

	repository := &stubReplyRepository{
		sendResult: messaging.SourceMessage{ID: "m_reply", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
		fetchResults: map[string]messaging.SourceMessage{
			"m_child": {ID: "m_child", ChannelID: "c_123", ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
			"m_root":  {ID: "m_root", ChannelID: "c_123"},
		},
	}
	service := messaging.ReplyService{Repository: repository}

	result, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_child",
		Text:      "reply to reply",
		Preview:   true,
	})
	if err != nil {
		t.Fatalf("Reply() error = %v", err)
	}
	if result.Resolution.MessageRef == nil {
		t.Fatal("result.Resolution.MessageRef = nil, want normalized root reference")
	}
	if result.Resolution.MessageRef.MessageID != "m_root" {
		t.Fatalf("result.Resolution.MessageRef.MessageID = %q, want %q", result.Resolution.MessageRef.MessageID, "m_root")
	}
}

func TestReplyServiceRejectsFetchedMessageFromDifferentChannel(t *testing.T) {
	t.Parallel()

	service := messaging.ReplyService{
		Repository: &stubReplyRepository{
			fetchResult: messaging.SourceMessage{ID: "m_root", ChannelID: "c_other"},
		},
	}

	_, err := service.Reply(context.Background(), messaging.ReplyRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Text:      "hello",
		Preview:   true,
	})
	if err == nil {
		t.Fatal("Reply() error = nil, want channel mismatch rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestReplyResultRenderHumanIncludesActedOnAndCreatedReplyReferences(t *testing.T) {
	t.Parallel()

	result := messaging.ReplyResult{
		Message: targeting.MessageReference{
			MessageID:        "m_root",
			ConversationKind: "channel",
			ChannelID:        "c_123",
			ChannelName:      "bot",
		},
		Text: "hello",
		Reply: &targeting.MessageReference{
			MessageID:           "m_reply",
			ConversationKind:    "thread_reply",
			ChannelID:           "c_123",
			ChannelName:         "bot",
			ThreadRootMessageID: "m_root",
		},
	}

	var output bytes.Buffer
	if err := result.RenderHuman(&output); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if !strings.Contains(output.String(), "Sent reply to message=m_root channel=bot") {
		t.Fatalf("RenderHuman() output = %q, want acted-on message line", output.String())
	}
	if !strings.Contains(output.String(), "Reply: id=m_reply") {
		t.Fatalf("RenderHuman() output = %q, want created reply line", output.String())
	}
}
