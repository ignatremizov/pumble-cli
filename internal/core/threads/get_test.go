package threads_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
	"github.com/ignat/pumble-cli/internal/core/threads"
)

type stubRepository struct {
	channel               discovery.Conversation
	root                  messaging.SourceMessage
	replies               []messaging.SourceMessage
	getChannelCalls       int
	fetchMessageCalls     int
	fetchThreadReplyCalls int
	lastSelector          messaging.ChannelSelector
	lastRootMessageID     string
	getChannelErr         error
	fetchMessageErr       error
	fetchRepliesErr       error
}

func (repository *stubRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	repository.getChannelCalls++
	if repository.getChannelErr != nil {
		return discovery.Conversation{}, repository.getChannelErr
	}
	return repository.channel, nil
}

func (repository *stubRepository) FetchMessage(_ context.Context, selector messaging.ChannelSelector, messageID string) (messaging.SourceMessage, error) {
	repository.fetchMessageCalls++
	repository.lastSelector = selector
	repository.lastRootMessageID = messageID
	if repository.fetchMessageErr != nil {
		return messaging.SourceMessage{}, repository.fetchMessageErr
	}
	return repository.root, nil
}

func (repository *stubRepository) FetchThreadReplies(_ context.Context, selector messaging.ChannelSelector, rootMessageID string, _ int) ([]messaging.SourceMessage, error) {
	repository.fetchThreadReplyCalls++
	repository.lastSelector = selector
	repository.lastRootMessageID = rootMessageID
	if repository.fetchRepliesErr != nil {
		return nil, repository.fetchRepliesErr
	}
	return repository.replies, nil
}

type stubUsers struct {
	users []discovery.User
}

func (directory stubUsers) ListUsers(context.Context) ([]discovery.User, error) {
	return directory.users, nil
}

func TestServiceGetPreservesUpstreamReplyOrder(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		root: messaging.SourceMessage{
			ID:             "m_root",
			ChannelID:      "c_123",
			Author:         "u_1",
			Text:           "root",
			TimestampMilli: 20,
			ThreadRootInfo: map[string]any{"repliesCount": 2},
		},
		replies: []messaging.SourceMessage{
			{ID: "m_reply_2", ChannelID: "c_123", Author: "u_2", Text: "second", TimestampMilli: 40, ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
			{ID: "m_reply_1", ChannelID: "c_123", Author: "u_1", Text: "first", TimestampMilli: 30, ThreadReplyInfo: map[string]any{"threadRootId": "m_root"}},
		},
	}

	service := threads.Service{
		Repository: repository,
		Users: stubUsers{users: []discovery.User{
			{ID: "u_1", Name: "Ann Morrison", Email: "ann@example.com"},
			{ID: "u_2", Name: "Ben Carter", Email: "ben@example.com"},
		}},
	}

	view, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelName: "bot"},
		MessageID: "m_root",
	})
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if repository.fetchMessageCalls != 1 || repository.fetchThreadReplyCalls != 1 {
		t.Fatalf("fetch calls = root:%d replies:%d, want 1/1", repository.fetchMessageCalls, repository.fetchThreadReplyCalls)
	}
	if repository.lastSelector.ChannelID != "c_123" {
		t.Fatalf("lastSelector = %#v, want canonical channel selector", repository.lastSelector)
	}
	if view.Root.Ref.MessageID != "m_root" || view.Root.Ref.ConversationKind != "channel" {
		t.Fatalf("root = %#v, want channel root reference", view.Root.Ref)
	}
	if len(view.Replies) != 2 {
		t.Fatalf("replies len = %d, want 2", len(view.Replies))
	}
	if view.Replies[0].Ref.MessageID != "m_reply_2" || view.Replies[1].Ref.MessageID != "m_reply_1" {
		t.Fatalf("replies = %#v, want upstream reply order preserved", view.Replies)
	}
	if view.Replies[0].Ref.ThreadRootMessageID != "m_root" {
		t.Fatalf("threadRootMessageId = %q, want %q", view.Replies[0].Ref.ThreadRootMessageID, "m_root")
	}
}

func TestServiceGetRejectsReplyWithMismatchedRoot(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			root: messaging.SourceMessage{
				ID:             "m_root",
				ChannelID:      "c_123",
				Text:           "root",
				ThreadRootInfo: map[string]any{"repliesCount": 1},
			},
			replies: []messaging.SourceMessage{{
				ID:              "m_reply_1",
				ChannelID:       "c_123",
				Text:            "reply",
				ThreadReplyInfo: map[string]any{"threadRootId": "m_other"},
			}},
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
	})
	if err == nil {
		t.Fatal("Get() error = nil, want mismatched root rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestServiceGetRejectsRepliesPayloadThatIncludesRootMessage(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			root: messaging.SourceMessage{
				ID:             "m_root",
				ChannelID:      "c_123",
				Text:           "root",
				ThreadRootInfo: map[string]any{"repliesCount": 1},
			},
			replies: []messaging.SourceMessage{{
				ID:              "m_root",
				ChannelID:       "c_123",
				Text:            "root duplicate",
				ThreadReplyInfo: map[string]any{"threadRootId": "m_root"},
			}},
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
	})
	if err == nil {
		t.Fatal("Get() error = nil, want duplicate-root rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestServiceGetRejectsExplicitZeroLimit(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:      discovery.ConversationKindChannel,
				ChannelID: "c_123",
			},
			root: messaging.SourceMessage{
				ID:             "m_root",
				ChannelID:      "c_123",
				ThreadRootInfo: map[string]any{"repliesCount": 0},
			},
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel:       messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID:     "m_root",
		Limit:         0,
		LimitProvided: true,
	})
	if err == nil {
		t.Fatal("Get() error = nil, want explicit zero limit rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageConfig)
}

func TestServiceGetRejectsEmptyMessageIDAsResolutionFailure(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:      discovery.ConversationKindChannel,
				ChannelID: "c_123",
			},
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
	})
	if err == nil {
		t.Fatal("Get() error = nil, want empty-message rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestServiceGetRejectsFetchedRootIDMismatch(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			root: messaging.SourceMessage{
				ID:             "m_other",
				ChannelID:      "c_123",
				Text:           "root",
				ThreadRootInfo: map[string]any{"repliesCount": 1},
			},
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
	})
	if err == nil {
		t.Fatal("Get() error = nil, want fetched-root mismatch rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestServiceGetRejectsFetchedRootFromDifferentChannel(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			root: messaging.SourceMessage{
				ID:             "m_root",
				ChannelID:      "c_other",
				Text:           "root",
				ThreadRootInfo: map[string]any{"repliesCount": 1},
			},
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
	})
	if err == nil {
		t.Fatal("Get() error = nil, want fetched-root channel mismatch rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestServiceGetRejectsReplyMessageAsThreadRoot(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			root: messaging.SourceMessage{
				ID:        "m_reply",
				ChannelID: "c_123",
				Text:      "reply",
				ThreadReplyInfo: map[string]any{
					"threadRootId": "m_root",
				},
			},
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_reply",
	})
	if err == nil {
		t.Fatal("Get() error = nil, want reply-as-root rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestServiceGetSupportsEmptyReplyThreads(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			root: messaging.SourceMessage{
				ID:             "m_root",
				ChannelID:      "c_123",
				Text:           "root",
				ThreadRootInfo: map[string]any{"repliesCount": 0},
			},
			replies: nil,
		},
	}

	view, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
	})
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if len(view.Replies) != 0 {
		t.Fatalf("replies len = %d, want 0", len(view.Replies))
	}
	if view.VisibilityScope != "visible replies only" {
		t.Fatalf("visibilityScope = %q, want %q", view.VisibilityScope, "visible replies only")
	}
}

func TestViewRenderHumanMarksEmptyRepliesExplicitly(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	err := (threads.View{
		Root: messaging.InspectedMessage{
			Ref: targeting.MessageReference{
				MessageID:        "m_root",
				ConversationKind: "channel",
				ChannelID:        "c_123",
				ChannelName:      "bot",
			},
			Text: "root",
		},
		Replies:         nil,
		VisibilityScope: "visible replies only",
	}).RenderHuman(&output)
	if err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if !strings.Contains(output.String(), "Replies:\n  []\n") {
		t.Fatalf("output = %q, want explicit empty replies marker", output.String())
	}
}

func TestViewRenderHumanSanitizesHeadingFields(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	err := (threads.View{
		Root: messaging.InspectedMessage{
			Ref: targeting.MessageReference{
				MessageID:   "m_root\x1b[31m",
				ChannelName: "bot\rname",
			},
			Text: "root",
		},
		VisibilityScope: "visible\x1b[31m replies only",
	}).RenderHuman(&output)
	if err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if strings.Contains(output.String(), "\x1b") || strings.Contains(output.String(), "\r") {
		t.Fatalf("output = %q, want control characters stripped", output.String())
	}
}

func TestServiceGetRejectsNonPositiveExplicitLimit(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_root",
		Limit:     -1,
	})
	if err == nil {
		t.Fatal("Get() error = nil, want invalid limit")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageConfig)
}

func TestServiceGetSurfacesMissingRootFailure(t *testing.T) {
	t.Parallel()

	service := threads.Service{
		Repository: &stubRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			fetchMessageErr: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "root not found"),
		},
	}

	_, err := service.Get(context.Background(), threads.GetRequest{
		Channel:   messaging.ChannelSelector{ChannelName: "bot"},
		MessageID: "m_root",
	})
	if err == nil {
		t.Fatal("Get() error = nil, want root failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func assertAppError(t *testing.T, err error, wantCode coreerrors.Code, wantStage coreerrors.Stage) *coreerrors.Error {
	t.Helper()

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != wantCode {
		t.Fatalf("code = %q, want %q", appErr.Code, wantCode)
	}
	if appErr.Stage != wantStage {
		t.Fatalf("stage = %q, want %q", appErr.Stage, wantStage)
	}
	return appErr
}
