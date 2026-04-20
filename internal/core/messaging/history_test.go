package messaging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type stubHistoryRepository struct {
	channel             discovery.Conversation
	messages            []messaging.SourceMessage
	lastHistorySelector messaging.ChannelSelector
	lastSearchSelector  messaging.ChannelSelector
	historyCalls        int
	searchCalls         int
}

func (repository *stubHistoryRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	return repository.channel, nil
}

func (repository *stubHistoryRepository) ListChannelMessages(_ context.Context, selector messaging.ChannelSelector, _ int) ([]messaging.SourceMessage, error) {
	repository.historyCalls++
	repository.lastHistorySelector = selector
	return repository.messages, nil
}

func (repository *stubHistoryRepository) SearchChannelMessages(_ context.Context, selector messaging.ChannelSelector, _ string) ([]messaging.SourceMessage, error) {
	repository.searchCalls++
	repository.lastSearchSelector = selector
	return repository.messages, nil
}

type stubUsersDirectory struct {
	users []discovery.User
	err   error
}

func (directory stubUsersDirectory) ListUsers(context.Context) ([]discovery.User, error) {
	if directory.err != nil {
		return nil, directory.err
	}
	return directory.users, nil
}

func TestHistoryServiceShapesExplicitReferencesAndVisibleMetadata(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		messages: []messaging.SourceMessage{
			{
				ID:          "m_123",
				ChannelID:   "c_123",
				Author:      "u_1",
				Text:        "hello",
				Timestamp:   "2026-04-18T12:00:00Z",
				Reactions:   []map[string]any{{"emoji": "thumbsup", "count": 2, "reactedByMe": true}},
				Files:       []map[string]any{{"id": "f_1", "name": "design.pdf", "mimeType": "application/pdf", "path": "https://files.example/design.pdf"}},
				Attachments: []map[string]any{{"title": "notes.txt"}},
			},
		},
	}
	service := messaging.HistoryService{
		Repository: repository,
		Users: stubUsersDirectory{
			users: []discovery.User{{ID: "u_1", Name: "Ann Morrison", Email: "ann@example.com"}},
		},
	}

	result, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Limit:   10,
	})
	if err != nil {
		t.Fatalf("History() error = %v", err)
	}
	if result.Channel.ChannelID != "c_123" {
		t.Fatalf("History() channelId = %q, want %q", result.Channel.ChannelID, "c_123")
	}
	if len(result.Messages) != 1 {
		t.Fatalf("History() messages = %d, want 1", len(result.Messages))
	}

	message := result.Messages[0]
	if message.Ref.MessageID != "m_123" {
		t.Fatalf("message.ref.messageId = %q, want %q", message.Ref.MessageID, "m_123")
	}
	if message.Ref.ChannelName != "bot" {
		t.Fatalf("message.ref.channelName = %q, want %q", message.Ref.ChannelName, "bot")
	}
	if message.AuthorDisplay != "Ann Morrison <ann@example.com>" {
		t.Fatalf("message.authorDisplay = %q, want author label", message.AuthorDisplay)
	}
	if len(message.Reactions) != 1 || message.Reactions[0].Emoji != "thumbsup" {
		t.Fatalf("message.reactions = %#v, want thumbsup summary", message.Reactions)
	}
	if len(message.Files) != 2 {
		t.Fatalf("message.files = %d, want 2 shaped file references", len(message.Files))
	}
	if message.Files[0].LocatorState != "present" {
		t.Fatalf("message.files[0].locatorState = %q, want %q", message.Files[0].LocatorState, "present")
	}
	if message.Files[1].LocatorState != "missing" {
		t.Fatalf("message.files[1].locatorState = %q, want %q", message.Files[1].LocatorState, "missing")
	}
}

func TestHistoryServicePreservesExplicitZeroReplyCount(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		messages: []messaging.SourceMessage{
			{
				ID:             "m_root",
				ChannelID:      "c_123",
				Text:           "root",
				ThreadRootInfo: map[string]any{"repliesCount": 0},
			},
		},
	}
	service := messaging.HistoryService{Repository: repository}

	result, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Limit:   10,
	})
	if err != nil {
		t.Fatalf("History() error = %v", err)
	}
	if result.Messages[0].ReplyCount == nil || *result.Messages[0].ReplyCount != 0 {
		t.Fatalf("replyCount = %#v, want explicit zero", result.Messages[0].ReplyCount)
	}
	if !result.Messages[0].IsThreadRoot {
		t.Fatal("isThreadRoot = false, want true for explicit zero-reply thread root")
	}
}

func TestRenderInspectedMessageShowsThreadRootReplyCount(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	replyCount := 2
	err := messaging.RenderInspectedMessage(&output, messaging.InspectedMessage{
		Ref: targeting.MessageReference{
			MessageID:        "m_root",
			ConversationKind: "channel",
			ChannelID:        "c_123",
			ChannelName:      "bot",
		},
		Text:         "root",
		IsThreadRoot: true,
		ReplyCount:   &replyCount,
	})
	if err != nil {
		t.Fatalf("RenderInspectedMessage() error = %v", err)
	}
	if !strings.Contains(output.String(), "thread: root replies=2") {
		t.Fatalf("output = %q, want thread-root marker", output.String())
	}
}

func TestRenderInspectedMessagePreservesMultilineTextIndentation(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	err := messaging.RenderInspectedMessage(&output, messaging.InspectedMessage{
		Ref: targeting.MessageReference{
			MessageID:        "m_123",
			ConversationKind: "channel",
			ChannelID:        "c_123",
			ChannelName:      "bot",
		},
		Text: "first line\nsecond line",
	})
	if err != nil {
		t.Fatalf("RenderInspectedMessage() error = %v", err)
	}
	if !strings.Contains(output.String(), "  text: first line\n    second line\n") {
		t.Fatalf("output = %q, want indented multiline text", output.String())
	}
}

func TestRenderInspectedMessageSanitizesControlCharacters(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	err := messaging.RenderInspectedMessage(&output, messaging.InspectedMessage{
		Ref: targeting.MessageReference{
			MessageID:        "m_\x1b[31m123",
			ConversationKind: "channel",
			ChannelID:        "c_123",
			ChannelName:      "bot\rname",
		},
		AuthorDisplay: "Ann\x1b[2J",
		Text:          "first\rline\nsecond\x1b[31mline",
	})
	if err != nil {
		t.Fatalf("RenderInspectedMessage() error = %v", err)
	}
	rendered := output.String()
	if strings.Contains(rendered, "\x1b") || strings.Contains(rendered, "\r") {
		t.Fatalf("output = %q, want control characters stripped", rendered)
	}
}

func TestRenderInspectedMessageSanitizesThreadAndThumbnailMetadata(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	err := messaging.RenderInspectedMessage(&output, messaging.InspectedMessage{
		Ref: targeting.MessageReference{
			MessageID:           "m_123",
			ConversationKind:    "thread_reply",
			ChannelID:           "c_123",
			ChannelName:         "bot",
			ThreadRootMessageID: "m_root\x1b[31m",
		},
		Text: "ok",
		Files: []files.Reference{
			{Name: "design.pdf", Thumbnails: []string{"https://files/pic\x1b[2J"}},
		},
	})
	if err != nil {
		t.Fatalf("RenderInspectedMessage() error = %v", err)
	}
	rendered := output.String()
	if strings.Contains(rendered, "\x1b") || strings.Contains(rendered, "\r") {
		t.Fatalf("output = %q, want control characters stripped", rendered)
	}
}

func TestHistoryResultRenderHumanSanitizesHeadingFields(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	err := (messaging.HistoryResult{
		Channel:         messaging.ChannelContext{ChannelName: "bot\rname"},
		VisibilityScope: "visible\x1b[31m only",
	}).RenderHuman(&output)
	if err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if strings.Contains(output.String(), "\x1b") || strings.Contains(output.String(), "\r") {
		t.Fatalf("RenderHuman() output = %q, want control characters stripped", output.String())
	}
}

func TestSearchServiceRequiresScopedQuery(t *testing.T) {
	t.Parallel()

	service := messaging.SearchService{}
	_, err := service.Search(context.Background(), messaging.SearchRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Query:   "   ",
	})
	if err == nil {
		t.Fatal("Search() error = nil, want missing query error")
	}
}

func TestHistoryServiceRejectsMismatchedResolvedChannel(t *testing.T) {
	t.Parallel()

	service := messaging.HistoryService{
		Repository: &stubHistoryRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_other",
				ChannelName: "other",
			},
		},
	}

	_, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Limit:   10,
	})
	if err == nil {
		t.Fatal("History() error = nil, want mismatched-channel rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestHistoryServiceAcceptsResolvedChannelWithCanonicalNameOnly(t *testing.T) {
	t.Parallel()

	service := messaging.HistoryService{
		Repository: &stubHistoryRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelName: "bot",
			},
		},
	}

	result, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Limit:   10,
	})
	if err == nil {
		if result.Channel.ChannelName != "bot" {
			t.Fatalf("result.Channel.ChannelName = %q, want %q", result.Channel.ChannelName, "bot")
		}
		return
	}
	t.Fatalf("History() error = %v, want nil for canonical-name-only resolution", err)
}

func TestHistoryServiceRejectsMessageFromDifferentChannel(t *testing.T) {
	t.Parallel()

	service := messaging.HistoryService{
		Repository: &stubHistoryRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			messages: []messaging.SourceMessage{
				{ID: "m_123", ChannelID: "c_other", Text: "hello"},
			},
		},
	}

	_, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Limit:   10,
	})
	if err == nil {
		t.Fatal("History() error = nil, want mixed-channel rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestHistoryServiceRejectsNonPositiveLimit(t *testing.T) {
	t.Parallel()

	service := messaging.HistoryService{}
	_, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Limit:   0,
	})
	if err == nil {
		t.Fatal("History() error = nil, want invalid limit error")
	}
}

func TestHistoryServiceRequiresRepository(t *testing.T) {
	t.Parallel()

	service := messaging.HistoryService{}
	_, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Limit:   1,
	})
	if err == nil {
		t.Fatal("History() error = nil, want missing repository rejection")
	}
}

func TestChannelSelectorValidateRejectsMissingOrMixedSelectors(t *testing.T) {
	t.Parallel()

	tests := []messaging.ChannelSelector{
		{},
		{ChannelID: "c_1", ChannelName: "bot"},
	}
	for _, selector := range tests {
		if err := selector.Validate(); err == nil {
			t.Fatalf("Validate() error = nil for selector %#v", selector)
		}
	}
}

func TestHistoryServiceContinuesWhenAuthorEnrichmentFails(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		messages: []messaging.SourceMessage{
			{ID: "m_123", ChannelID: "c_123", Author: "u_1", Text: "hello"},
		},
	}
	service := messaging.HistoryService{
		Repository: repository,
		Users:      stubUsersDirectory{err: errors.New("user list unavailable")},
	}

	result, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Limit:   10,
	})
	if err != nil {
		t.Fatalf("History() error = %v, want graceful fallback", err)
	}
	if len(result.Messages) != 1 {
		t.Fatalf("History() messages = %d, want 1", len(result.Messages))
	}
	if result.Messages[0].AuthorDisplay != "u_1" {
		t.Fatalf("History() authorDisplay = %q, want raw author ID fallback", result.Messages[0].AuthorDisplay)
	}
}

func TestSearchServiceContinuesWhenAuthorEnrichmentFails(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		messages: []messaging.SourceMessage{
			{ID: "m_123", ChannelID: "c_123", Author: "u_1", Text: "hello"},
		},
	}
	service := messaging.SearchService{
		Repository: repository,
		Users:      stubUsersDirectory{err: errors.New("user list unavailable")},
	}

	result, err := service.Search(context.Background(), messaging.SearchRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Query:   "hello",
	})
	if err != nil {
		t.Fatalf("Search() error = %v, want graceful fallback", err)
	}
	if len(result.Messages) != 1 {
		t.Fatalf("Search() messages = %d, want 1", len(result.Messages))
	}
	if result.Messages[0].AuthorDisplay != "u_1" {
		t.Fatalf("Search() authorDisplay = %q, want raw author ID fallback", result.Messages[0].AuthorDisplay)
	}
}

func TestSearchServiceRejectsMessageFromDifferentChannel(t *testing.T) {
	t.Parallel()

	service := messaging.SearchService{
		Repository: &stubHistoryRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			messages: []messaging.SourceMessage{
				{ID: "m_123", ChannelID: "c_other", Text: "hello"},
			},
		},
	}

	_, err := service.Search(context.Background(), messaging.SearchRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Query:   "hello",
	})
	if err == nil {
		t.Fatal("Search() error = nil, want mixed-channel rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestSearchServiceRequiresRepository(t *testing.T) {
	t.Parallel()

	service := messaging.SearchService{}
	_, err := service.Search(context.Background(), messaging.SearchRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Query:   "hello",
	})
	if err == nil {
		t.Fatal("Search() error = nil, want missing repository rejection")
	}
}

func TestHistoryServiceUsesResolvedChannelSelectorDownstream(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		messages: []messaging.SourceMessage{
			{ID: "m_123", ChannelID: "c_123", Author: "u_1", Text: "hello"},
		},
	}
	service := messaging.HistoryService{
		Repository: repository,
		Users:      stubUsersDirectory{},
	}

	_, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Limit:   10,
	})
	if err != nil {
		t.Fatalf("History() error = %v", err)
	}

	want := messaging.ChannelSelector{ChannelID: "c_123"}
	if repository.lastHistorySelector != want {
		t.Fatalf("ListChannelMessages() selector = %#v, want %#v", repository.lastHistorySelector, want)
	}
}

func TestSearchServiceUsesResolvedChannelSelectorDownstream(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		messages: []messaging.SourceMessage{
			{ID: "m_123", ChannelID: "c_123", Author: "u_1", Text: "hello"},
		},
	}
	service := messaging.SearchService{
		Repository: repository,
		Users:      stubUsersDirectory{},
	}

	_, err := service.Search(context.Background(), messaging.SearchRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Query:   "hello",
	})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	want := messaging.ChannelSelector{ChannelID: "c_123"}
	if repository.lastSearchSelector != want {
		t.Fatalf("SearchChannelMessages() selector = %#v, want %#v", repository.lastSearchSelector, want)
	}
}

func TestHistoryServiceRejectsResolvedDMBeforeListingMessages(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:           discovery.ConversationKindDM,
			ConversationID: "dm_123",
		},
	}
	service := messaging.HistoryService{
		Repository: repository,
		Users:      stubUsersDirectory{},
	}

	_, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Limit:   10,
	})
	if err == nil {
		t.Fatal("History() error = nil, want channel-only rejection")
	}
	if repository.historyCalls != 0 {
		t.Fatalf("ListChannelMessages() calls = %d, want 0", repository.historyCalls)
	}
}

func TestSearchServiceRejectsResolvedDMGroupBeforeSearchingMessages(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:           discovery.ConversationKindDMGroup,
			ConversationID: "dmg_123",
		},
	}
	service := messaging.SearchService{
		Repository: repository,
		Users:      stubUsersDirectory{},
	}

	_, err := service.Search(context.Background(), messaging.SearchRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Query:   "hello",
	})
	if err == nil {
		t.Fatal("Search() error = nil, want channel-only rejection")
	}
	if repository.searchCalls != 0 {
		t.Fatalf("SearchChannelMessages() calls = %d, want 0", repository.searchCalls)
	}
}

func TestHistoryServiceRejectsResolvedChannelWithoutCanonicalSelector(t *testing.T) {
	t.Parallel()

	repository := &stubHistoryRepository{
		channel: discovery.Conversation{
			Kind:           discovery.ConversationKindChannel,
			ConversationID: "c_123",
		},
	}
	service := messaging.HistoryService{
		Repository: repository,
		Users:      stubUsersDirectory{},
	}

	_, err := service.History(context.Background(), messaging.HistoryRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Limit:   10,
	})
	if err == nil {
		t.Fatal("History() error = nil, want missing canonical selector rejection")
	}
	if repository.historyCalls != 0 {
		t.Fatalf("ListChannelMessages() calls = %d, want 0", repository.historyCalls)
	}
}

func TestHistoryResultRenderHumanPreservesThreadReplyContext(t *testing.T) {
	t.Parallel()

	result := messaging.HistoryResult{
		Channel: messaging.ChannelContext{
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		Messages: []messaging.InspectedMessage{
			{
				Ref: targeting.MessageReference{
					MessageID:           "m_reply",
					ConversationKind:    "thread_reply",
					ChannelID:           "c_123",
					ChannelName:         "bot",
					ThreadRootMessageID: "m_root",
					SentAt: func() *time.Time {
						value := time.Unix(0, 0).UTC()
						return &value
					}(),
				},
				Text: "reply text",
			},
		},
		VisibilityScope: "visible subset only",
	}

	var output strings.Builder
	if err := result.RenderHuman(&output); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if !strings.Contains(output.String(), "reply to message=m_root") {
		t.Fatalf("RenderHuman() output = %q, want thread reply context", output.String())
	}
}

func TestHistoryResultRenderHumanShowsCompleteVisibleFileMetadata(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, time.April, 18, 11, 59, 0, 0, time.UTC)
	updatedAt := time.Date(2026, time.April, 18, 12, 5, 0, 0, time.UTC)
	result := messaging.HistoryResult{
		Channel: messaging.ChannelContext{
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		Messages: []messaging.InspectedMessage{
			{
				Ref: targeting.MessageReference{
					MessageID:        "m_123",
					ConversationKind: "channel",
					ChannelID:        "c_123",
					ChannelName:      "bot",
				},
				Text: "file-bearing message",
				Files: []files.Reference{
					{
						FileID:       "f_123",
						Name:         "design.pdf",
						MIMEType:     "application/pdf",
						Path:         "https://files.example/design.pdf",
						Thumbnails:   []string{"https://files.example/thumb-1.png", "https://files.example/thumb-2.png"},
						CreatedAt:    &createdAt,
						UpdatedAt:    &updatedAt,
						LocatorState: "present",
					},
				},
			},
		},
		VisibilityScope: "visible subset only",
	}

	var output strings.Builder
	if err := result.RenderHuman(&output); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	rendered := output.String()
	for _, want := range []string{
		"1. design.pdf",
		"design.pdf",
		"fileId=f_123",
		"mimeType=application/pdf",
		"path=https://files.example/design.pdf",
		"thumbnails=https://files.example/thumb-1.png,https://files.example/thumb-2.png",
		"createdAt=2026-04-18T11:59:00Z",
		"updatedAt=2026-04-18T12:05:00Z",
		"locator=present",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("RenderHuman() output = %q, want substring %q", rendered, want)
		}
	}
}

func TestHistoryResultRenderHumanShowsAmbiguousFileLocatorState(t *testing.T) {
	t.Parallel()

	result := messaging.HistoryResult{
		Channel: messaging.ChannelContext{
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
		Messages: []messaging.InspectedMessage{
			{
				Ref: targeting.MessageReference{
					MessageID:        "m_123",
					ConversationKind: "channel",
					ChannelID:        "c_123",
					ChannelName:      "bot",
				},
				Text: "duplicate weak references",
				Files: []files.Reference{
					{Name: "notes.txt", LocatorState: "ambiguous"},
				},
			},
		},
		VisibilityScope: "visible subset only",
	}

	var output strings.Builder
	if err := result.RenderHuman(&output); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if !strings.Contains(output.String(), "locator=ambiguous") {
		t.Fatalf("RenderHuman() output = %q, want ambiguous locator state", output.String())
	}
}

func TestInspectedMessageJSONOmitsAbsentTimestamps(t *testing.T) {
	t.Parallel()

	message := messaging.InspectedMessage{
		Ref: targeting.MessageReference{
			MessageID:        "m_123",
			ConversationKind: "channel",
			ChannelID:        "c_123",
			ChannelName:      "bot",
		},
		Text: "hello",
		Files: []files.Reference{
			{
				FileID:       "f_123",
				Name:         "design.pdf",
				LocatorState: "missing",
			},
		},
	}

	raw, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	output := string(raw)
	if strings.Contains(output, "\"sentAt\"") {
		t.Fatalf("json output = %q, want no sentAt field", output)
	}
	if strings.Contains(output, "\"createdAt\"") {
		t.Fatalf("json output = %q, want no createdAt field", output)
	}
	if strings.Contains(output, "\"updatedAt\"") {
		t.Fatalf("json output = %q, want no updatedAt field", output)
	}
}

func TestInspectedMessageJSONPreservesAmbiguousFileLocatorState(t *testing.T) {
	t.Parallel()

	message := messaging.InspectedMessage{
		Ref: targeting.MessageReference{
			MessageID:        "m_123",
			ConversationKind: "channel",
			ChannelID:        "c_123",
			ChannelName:      "bot",
		},
		Text: "hello",
		Files: []files.Reference{
			{
				Name:         "notes.txt",
				LocatorState: "ambiguous",
			},
		},
	}

	raw, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	output := string(raw)
	if !strings.Contains(output, "\"locatorState\":\"ambiguous\"") {
		t.Fatalf("json output = %q, want ambiguous locatorState", output)
	}
}

func TestInspectedMessageJSONPreservesExposedEmptyFilesState(t *testing.T) {
	t.Parallel()

	message := messaging.ShapeInspectedMessage(messaging.SourceMessage{
		ID:          "m_123",
		ChannelID:   "c_123",
		Text:        "hello",
		Files:       []map[string]any{},
		Attachments: []map[string]any{},
	}, messaging.ChannelContext{ChannelID: "c_123", ChannelName: "bot"}, "Ann")

	raw, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	output := string(raw)
	if !strings.Contains(output, "\"filesExposed\":true") {
		t.Fatalf("json output = %q, want filesExposed=true", output)
	}
	if strings.Contains(output, "\"files\":") {
		t.Fatalf("json output = %q, want files omitted when no visible file references were exposed", output)
	}
}
