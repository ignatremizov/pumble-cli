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

type stubDeleteRepository struct {
	channel         discovery.Conversation
	getChannelCalls int
	fetchCalls      int
	deleteCalls     int
	lastMessageRef  targeting.MessageReference
	getChannelErr   error
	deleteErr       error
	fetchErr        error
	fetchResult     messaging.SourceMessage
}

func (repository *stubDeleteRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	repository.getChannelCalls++
	if repository.getChannelErr != nil {
		return discovery.Conversation{}, repository.getChannelErr
	}
	return repository.channel, nil
}

func (repository *stubDeleteRepository) FetchMessage(_ context.Context, selector messaging.ChannelSelector, messageID string) (messaging.SourceMessage, error) {
	repository.fetchCalls++
	if repository.fetchErr != nil {
		return messaging.SourceMessage{}, repository.fetchErr
	}
	if repository.fetchResult.ID != "" {
		return repository.fetchResult, nil
	}
	return messaging.SourceMessage{ID: messageID, ChannelID: selector.ChannelID}, nil
}

func (repository *stubDeleteRepository) DeleteMessage(_ context.Context, messageRef targeting.MessageReference) error {
	repository.deleteCalls++
	repository.lastMessageRef = messageRef
	return repository.deleteErr
}

func TestDeleteServicePreviewValidatesWithoutMutating(t *testing.T) {
	t.Parallel()

	repository := &stubDeleteRepository{
		channel: discovery.Conversation{
			Kind:      discovery.ConversationKindChannel,
			ChannelID: "c_123",
		},
	}
	service := messaging.DeleteService{Repository: repository}

	result, err := service.Delete(context.Background(), messaging.DeleteRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_123",
		Preview:   true,
	})
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if repository.deleteCalls != 0 {
		t.Fatalf("DeleteMessage() calls = %d, want 0", repository.deleteCalls)
	}
	if result.Message.MessageID != "m_123" || result.Message.ChannelID != "c_123" {
		t.Fatalf("message = %#v, want canonical message ref", result.Message)
	}
}

func TestDeleteServiceLiveUsesCanonicalMessageReference(t *testing.T) {
	t.Parallel()

	repository := &stubDeleteRepository{
		channel: discovery.Conversation{
			Kind:        discovery.ConversationKindChannel,
			ChannelID:   "c_123",
			ChannelName: "bot",
		},
	}
	service := messaging.DeleteService{Repository: repository}

	_, err := service.Delete(context.Background(), messaging.DeleteRequest{
		Channel:   messaging.ChannelSelector{ChannelName: "bot"},
		MessageID: "m_123",
	})
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if repository.deleteCalls != 1 {
		t.Fatalf("DeleteMessage() calls = %d, want 1", repository.deleteCalls)
	}
	if repository.lastMessageRef.ChannelID != "c_123" || repository.lastMessageRef.MessageID != "m_123" {
		t.Fatalf("lastMessageRef = %#v, want canonical message ref", repository.lastMessageRef)
	}
}

func TestDeleteServiceRejectsFetchedMessageFromDifferentChannel(t *testing.T) {
	t.Parallel()

	repository := &stubDeleteRepository{
		channel:     discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot"},
		fetchResult: messaging.SourceMessage{ID: "m_123", ChannelID: "c_other"},
	}
	service := messaging.DeleteService{Repository: repository}

	_, err := service.Delete(context.Background(), messaging.DeleteRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_123",
	})
	if err == nil {
		t.Fatal("Delete() error = nil, want fetched-channel mismatch failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestDeleteResultRenderHumanStaysTruthfulAboutDeletionOnly(t *testing.T) {
	t.Parallel()

	result := messaging.DeleteResult{
		Message: targeting.MessageReference{
			MessageID:        "m_123",
			ConversationKind: "channel",
			ChannelName:      "bot",
		},
	}

	var output bytes.Buffer
	if err := result.RenderHuman(&output); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if !strings.Contains(output.String(), "Deleted message=m_123 channel=bot") {
		t.Fatalf("RenderHuman() output = %q, want delete summary", output.String())
	}
	if strings.Contains(strings.ToLower(output.String()), "file") {
		t.Fatalf("RenderHuman() output = %q, want no file-retention claim", output.String())
	}
}

func TestDeleteResultRenderHumanSanitizesControlCharacters(t *testing.T) {
	t.Parallel()

	result := messaging.DeleteResult{
		Message: targeting.MessageReference{
			MessageID:   "m_\x1b[31m123",
			ChannelName: "bot\rname",
		},
	}

	var output bytes.Buffer
	if err := result.RenderHuman(&output); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if strings.Contains(output.String(), "\x1b") || strings.Contains(output.String(), "\r") {
		t.Fatalf("RenderHuman() output = %q, want control characters stripped", output.String())
	}
}

func TestDeleteServiceSurfacesRepositoryFailure(t *testing.T) {
	t.Parallel()

	service := messaging.DeleteService{
		Repository: &stubDeleteRepository{
			channel: discovery.Conversation{
				Kind:      discovery.ConversationKindChannel,
				ChannelID: "c_123",
			},
			deleteErr: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "delete rejected"),
		},
	}

	_, err := service.Delete(context.Background(), messaging.DeleteRequest{
		Channel:   messaging.ChannelSelector{ChannelID: "c_123"},
		MessageID: "m_123",
	})
	if err == nil {
		t.Fatal("Delete() error = nil, want repository failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}
