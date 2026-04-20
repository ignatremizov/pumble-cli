package reactions_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/reactions"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type stubRepository struct {
	getChannelCalls int
	fetchCalls      int
	addCalls        int
	removeCalls     int
	lastMessage     targeting.MessageReference
	lastEmoji       string
	addErr          error
	removeErr       error
	fetchErr        error
	fetchResult     messaging.SourceMessage
	getChannelErr   error
}

func (repository *stubRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	repository.getChannelCalls++
	if repository.getChannelErr != nil {
		return discovery.Conversation{}, repository.getChannelErr
	}
	return discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot"}, nil
}

func (repository *stubRepository) FetchMessage(_ context.Context, _ messaging.ChannelSelector, _ string) (messaging.SourceMessage, error) {
	repository.fetchCalls++
	if repository.fetchErr != nil {
		return messaging.SourceMessage{}, repository.fetchErr
	}
	if repository.fetchResult.ID != "" || repository.fetchResult.ThreadReplyInfo != nil {
		return repository.fetchResult, nil
	}
	return messaging.SourceMessage{ID: "m_123", ChannelID: "c_123"}, nil
}

func (repository *stubRepository) AddReaction(_ context.Context, messageRef targeting.MessageReference, emoji string) error {
	repository.addCalls++
	repository.lastMessage = messageRef
	repository.lastEmoji = emoji
	return repository.addErr
}

func (repository *stubRepository) RemoveReaction(_ context.Context, messageRef targeting.MessageReference, emoji string) error {
	repository.removeCalls++
	repository.lastMessage = messageRef
	repository.lastEmoji = emoji
	return repository.removeErr
}

func TestServiceAddPreviewValidatesWithoutMutating(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{}
	service := reactions.Service{Repository: repository}

	result, err := service.Add(context.Background(), reactions.MutationRequest{
		MessageID:   "m_123",
		ChannelName: "bot",
		Emoji:       ":wave:",
		Preview:     true,
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if repository.addCalls != 0 || repository.removeCalls != 0 {
		t.Fatalf("repository calls = add:%d remove:%d, want 0/0", repository.addCalls, repository.removeCalls)
	}
	if repository.fetchCalls != 1 {
		t.Fatalf("FetchMessage() calls = %d, want 1", repository.fetchCalls)
	}
	if result.Action != reactions.ActionAdd {
		t.Fatalf("action = %q, want %q", result.Action, reactions.ActionAdd)
	}
	if result.Message.ChannelName != "bot" || result.Message.MessageID != "m_123" {
		t.Fatalf("message = %#v, want explicit message reference", result.Message)
	}
}

func TestServiceRemoveMutatesWithExplicitReference(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{}
	service := reactions.Service{Repository: repository}

	result, err := service.Remove(context.Background(), reactions.MutationRequest{
		MessageID: "m_123",
		ChannelID: "c_123",
		Emoji:     ":wave:",
	})
	if err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if repository.removeCalls != 1 {
		t.Fatalf("RemoveReaction() calls = %d, want 1", repository.removeCalls)
	}
	if repository.lastMessage.ChannelID != "c_123" || repository.lastMessage.MessageID != "m_123" {
		t.Fatalf("lastMessage = %#v, want explicit message ref", repository.lastMessage)
	}
	if repository.lastEmoji != ":wave:" {
		t.Fatalf("lastEmoji = %q, want %q", repository.lastEmoji, ":wave:")
	}
	if result.Action != reactions.ActionRemove {
		t.Fatalf("action = %q, want %q", result.Action, reactions.ActionRemove)
	}
}

func TestServiceRemoveRejectsMissingMessageReference(t *testing.T) {
	t.Parallel()

	_, err := (reactions.Service{}).Remove(context.Background(), reactions.MutationRequest{
		ChannelName: "bot",
		Emoji:       ":wave:",
	})
	if err == nil {
		t.Fatal("Remove() error = nil, want explicit reference failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestServiceRemoveSurfacesNonRemovableReactionError(t *testing.T) {
	t.Parallel()

	service := reactions.Service{
		Repository: &stubRepository{
			removeErr: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "reaction was not present"),
		},
	}

	_, err := service.Remove(context.Background(), reactions.MutationRequest{
		MessageID: "m_123",
		ChannelID: "c_123",
		Emoji:     ":wave:",
	})
	if err == nil {
		t.Fatal("Remove() error = nil, want repository failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func TestServiceRejectsBlankEmojiBeforeRemoteResolution(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{}
	service := reactions.Service{Repository: repository}

	_, err := service.Add(context.Background(), reactions.MutationRequest{
		MessageID:   "m_123",
		ChannelName: "bot",
		Emoji:       " \n\t ",
	})
	if err == nil {
		t.Fatal("Add() error = nil, want blank-emoji rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageConfig)
	if repository.getChannelCalls != 0 {
		t.Fatalf("GetChannel() calls = %d, want 0 before local validation failure", repository.getChannelCalls)
	}
}

func TestServiceRejectsMismatchedResolvedChannel(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{}
	service := reactions.Service{Repository: repository}

	_, err := service.Remove(context.Background(), reactions.MutationRequest{
		MessageID: "m_123",
		ChannelID: "c_other",
		Emoji:     ":wave:",
	})
	if err == nil {
		t.Fatal("Remove() error = nil, want mismatched-channel rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestServiceMapsMissingChannelLookupToResolutionFailure(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{
		getChannelErr: coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "channel not found"),
			map[string]any{"status": 404},
		),
	}
	service := reactions.Service{Repository: repository}

	_, err := service.Add(context.Background(), reactions.MutationRequest{
		MessageID: "m_123",
		ChannelID: "c_missing",
		Emoji:     ":wave:",
		Preview:   true,
	})
	if err == nil {
		t.Fatal("Add() error = nil, want missing-channel rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestMutationResultRenderHumanIncludesActionAndEmoji(t *testing.T) {
	t.Parallel()

	result := reactions.MutationResult{
		Action: reactions.ActionRemove,
		Message: targeting.MessageReference{
			MessageID:        "m_123",
			ConversationKind: "channel",
			ChannelName:      "bot",
		},
		Emoji: ":wave:",
	}

	var output bytes.Buffer
	if err := result.RenderHuman(&output); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if !strings.Contains(output.String(), "Removed reaction :wave: on message=m_123 channel=bot") {
		t.Fatalf("RenderHuman() output = %q, want action summary", output.String())
	}
}

func TestServiceRejectsMissingTargetMessageBeforeMutation(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{
		fetchErr: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "message not found"),
	}
	service := reactions.Service{Repository: repository}

	_, err := service.Add(context.Background(), reactions.MutationRequest{
		MessageID:   "m_missing",
		ChannelName: "bot",
		Emoji:       ":wave:",
		Preview:     true,
	})
	if err == nil {
		t.Fatal("Add() error = nil, want message lookup failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageRemote)
}

func TestServiceRejectsFetchedMessageIDMismatch(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{
		fetchResult: messaging.SourceMessage{ID: "m_other"},
	}
	service := reactions.Service{Repository: repository}

	_, err := service.Add(context.Background(), reactions.MutationRequest{
		MessageID:   "m_123",
		ChannelName: "bot",
		Emoji:       ":wave:",
	})
	if err == nil {
		t.Fatal("Add() error = nil, want fetched-id mismatch failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
}

func TestServiceRejectsFetchedMessageFromDifferentChannel(t *testing.T) {
	t.Parallel()

	repository := &stubRepository{
		fetchResult: messaging.SourceMessage{ID: "m_123", ChannelID: "c_other"},
	}
	service := reactions.Service{Repository: repository}

	_, err := service.Add(context.Background(), reactions.MutationRequest{
		MessageID:   "m_123",
		ChannelName: "bot",
		Emoji:       ":wave:",
	})
	if err == nil {
		t.Fatal("Add() error = nil, want fetched-channel mismatch failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageResolution)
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
