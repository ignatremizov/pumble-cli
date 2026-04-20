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

type stubEditRepository struct {
	channel         discovery.Conversation
	getChannelCalls int
	fetchCalls      int
	editCalls       int
	lastMessageRef  targeting.MessageReference
	lastText        string
	getChannelErr   error
	editErr         error
	fetchErr        error
	fetchResult     messaging.SourceMessage
}

func (repository *stubEditRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	repository.getChannelCalls++
	if repository.getChannelErr != nil {
		return discovery.Conversation{}, repository.getChannelErr
	}
	return repository.channel, nil
}

func (repository *stubEditRepository) FetchMessage(_ context.Context, selector messaging.ChannelSelector, messageID string) (messaging.SourceMessage, error) {
	repository.fetchCalls++
	if repository.fetchErr != nil {
		return messaging.SourceMessage{}, repository.fetchErr
	}
	if repository.fetchResult.ID != "" || repository.fetchResult.ThreadReplyInfo != nil {
		return repository.fetchResult, nil
	}
	return messaging.SourceMessage{ID: messageID, ChannelID: selector.ChannelID}, nil
}

func (repository *stubEditRepository) EditMessage(_ context.Context, messageRef targeting.MessageReference, text string) error {
	repository.editCalls++
	repository.lastMessageRef = messageRef
	repository.lastText = text
	return repository.editErr
}

func TestEditServicePreviewValidatesWithoutMutating(t *testing.T) {
	t.Parallel()

	repository := &stubEditRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
	}
	service := messaging.EditService{Repository: repository}

	result, err := service.Edit(context.Background(), messaging.EditRequest{
		Channel:   messaging.ChannelSelector{ChannelName: "bot"},
		MessageID: "m_123",
		Text:      "  @ann updated body  ",
		Preview:   true,
	})
	if err != nil {
		t.Fatalf("Edit() error = %v", err)
	}
	if repository.editCalls != 0 {
		t.Fatalf("EditMessage() calls = %d, want 0", repository.editCalls)
	}
	if result.Text != "  @ann updated body  " {
		t.Fatalf("text = %q, want authored whitespace preserved", result.Text)
	}
	if result.Message.ChannelID != "c_123" {
		t.Fatalf("message = %#v, want canonical channel ref", result.Message)
	}
}

func TestEditServiceLiveUsesCanonicalChannelID(t *testing.T) {
	t.Parallel()

	repository := &stubEditRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
	}
	service := messaging.EditService{Repository: repository}

	_, err := service.Edit(context.Background(), messaging.EditRequest{
		Channel:   messaging.ChannelSelector{ChannelName: "bot"},
		MessageID: "m_123",
		Text:      "replacement",
	})
	if err != nil {
		t.Fatalf("Edit() error = %v", err)
	}
	if repository.editCalls != 1 {
		t.Fatalf("EditMessage() calls = %d, want 1", repository.editCalls)
	}
	if repository.lastMessageRef.ChannelID != "c_123" || repository.lastMessageRef.MessageID != "m_123" {
		t.Fatalf("lastMessageRef = %#v, want canonical message ref", repository.lastMessageRef)
	}
	if repository.lastText != "replacement" {
		t.Fatalf("lastText = %q, want %q", repository.lastText, "replacement")
	}
}

func TestEditServiceRejectsMismatchedFetchedMessageID(t *testing.T) {
	t.Parallel()

	repository := &stubEditRepository{
		channel:     discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot"},
		fetchResult: messaging.SourceMessage{ID: "m_other", ChannelID: "c_123"},
	}
	service := messaging.EditService{Repository: repository}

	_, err := service.Edit(context.Background(), messaging.EditRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_123",
		Text:      "replacement",
	})
	if err == nil {
		t.Fatal("Edit() error = nil, want fetched-id mismatch failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestEditServiceRejectsFetchedMessageFromDifferentChannel(t *testing.T) {
	t.Parallel()

	repository := &stubEditRepository{
		channel:     discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot"},
		fetchResult: messaging.SourceMessage{ID: "m_123", ChannelID: "c_other"},
	}
	service := messaging.EditService{Repository: repository}

	_, err := service.Edit(context.Background(), messaging.EditRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_123",
		Text:      "replacement",
	})
	if err == nil {
		t.Fatal("Edit() error = nil, want fetched-channel mismatch failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestEditServiceRenderHumanUsesPreviewLabel(t *testing.T) {
	t.Parallel()

	result := messaging.EditResult{
		Preview: true,
		Message: targeting.MessageReference{
			MessageID:        "m_123",
			ConversationKind: "channel",
			ChannelName:      "bot",
		},
		Text: "replacement",
	}

	var output bytes.Buffer
	if err := result.RenderHuman(&output); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if !strings.Contains(output.String(), "Preview message=m_123 channel=bot") {
		t.Fatalf("RenderHuman() output = %q, want preview delete wording", output.String())
	}
}

func TestEditServiceSurfacesRepositoryFailure(t *testing.T) {
	t.Parallel()

	service := messaging.EditService{
		Repository: &stubEditRepository{
			channel: discovery.Conversation{
				Kind:      discovery.ConversationKindChannel,
				ChannelID: "c_123",
			},
			editErr: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "edit rejected"),
		},
	}

	_, err := service.Edit(context.Background(), messaging.EditRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_123",
		Text:      "replacement",
	})
	if err == nil {
		t.Fatal("Edit() error = nil, want repository failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func TestEditServiceMapsMissingChannelLookupToResolutionFailure(t *testing.T) {
	t.Parallel()

	service := messaging.EditService{
		Repository: &stubEditRepository{
			getChannelErr: coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "channel not found"),
				map[string]any{"status": 404},
			),
		},
	}

	_, err := service.Edit(context.Background(), messaging.EditRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_missing"},
		MessageID: "m_123",
		Text:      "replacement",
	})
	if err == nil {
		t.Fatal("Edit() error = nil, want missing-channel rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}
