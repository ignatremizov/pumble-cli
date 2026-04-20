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

type stubChannelTargetResolver struct {
	result targeting.ResolutionResult
	err    error
}

func (resolver stubChannelTargetResolver) ResolveTargetInput(context.Context, string) (targeting.ResolutionResult, error) {
	if resolver.err != nil {
		return targeting.ResolutionResult{}, resolver.err
	}
	return resolver.result, nil
}

type stubChannelSendRepository struct {
	conversations []discovery.Conversation
	getChannel    discovery.Conversation
	sendCalls     int
	lastSelector  messaging.ChannelSelector
	lastText      string
	sendResult    messaging.SourceMessage
	sendErr       error
	listErr       error
}

func (repository *stubChannelSendRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	if repository.getChannel.Kind != "" || repository.getChannel.ChannelID != "" || repository.getChannel.ChannelName != "" || repository.getChannel.ConversationID != "" {
		return repository.getChannel, nil
	}
	if len(repository.conversations) > 0 {
		return repository.conversations[0], nil
	}
	return discovery.Conversation{}, nil
}

func (repository *stubChannelSendRepository) ListConversations(context.Context) ([]discovery.Conversation, error) {
	if repository.listErr != nil {
		return nil, repository.listErr
	}
	return repository.conversations, nil
}

func (repository *stubChannelSendRepository) SendChannelMessage(_ context.Context, selector messaging.ChannelSelector, text string) (messaging.SourceMessage, error) {
	repository.sendCalls++
	repository.lastSelector = selector
	repository.lastText = text
	if repository.sendErr != nil {
		return messaging.SourceMessage{}, repository.sendErr
	}
	return repository.sendResult, nil
}

func TestSendChannelServicePreviewResolvesVisibleChannelWithoutSending(t *testing.T) {
	t.Parallel()

	repository := &stubChannelSendRepository{
		conversations: []discovery.Conversation{
			{Kind: discovery.ConversationKindChannel, ConversationID: "c_123", ChannelID: "c_123", ChannelName: "bot", DisplayLabel: "#bot"},
		},
	}
	service := messaging.SendChannelService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.SendChannelRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Text:    "deploy complete",
		Preview: true,
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 0 {
		t.Fatalf("SendChannelMessage() calls = %d, want 0 in preview", repository.sendCalls)
	}
	if !result.Preview {
		t.Fatal("result.Preview = false, want true")
	}
	if result.Target.ChannelID != "c_123" || result.Target.ChannelName != "bot" {
		t.Fatalf("target = %#v, want canonical channel target", result.Target)
	}
	if result.Message != nil {
		t.Fatalf("message = %#v, want nil in preview", result.Message)
	}
}

func TestSendChannelServiceUsesAliasResolvedTargetForLiveSend(t *testing.T) {
	t.Parallel()

	repository := &stubChannelSendRepository{
		conversations: []discovery.Conversation{
			{Kind: discovery.ConversationKindChannel, ConversationID: "c_123", ChannelID: "c_123", ChannelName: "bot", DisplayLabel: "#bot"},
		},
		sendResult: messaging.SourceMessage{ID: "m_123"},
	}
	service := messaging.SendChannelService{
		Repository: repository,
		Targets: stubChannelTargetResolver{
			result: targeting.ResolutionResult{
				Input:            "deploys",
				InputKind:        "target",
				SelectedInput:    "c_123",
				ResolutionSource: targeting.SourceAlias,
				Status:           targeting.StatusResolved,
				Selected: targeting.ResolvedTarget{
					Kind:         targeting.TargetChannel,
					ChannelID:    "c_123",
					ChannelName:  "bot",
					DisplayLabel: "#bot",
				},
			},
		},
	}

	result, err := service.Send(context.Background(), messaging.SendChannelRequest{
		Target: "deploys",
		Text:   "deploy complete",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendChannelMessage() calls = %d, want 1", repository.sendCalls)
	}
	if repository.lastSelector.ChannelID != "c_123" || repository.lastSelector.ChannelName != "" {
		t.Fatalf("lastSelector = %#v, want canonical channelId-only selector", repository.lastSelector)
	}
	if repository.lastText != "deploy complete" {
		t.Fatalf("lastText = %q, want %q", repository.lastText, "deploy complete")
	}
	if result.Resolution.ResolutionSource != targeting.SourceAlias {
		t.Fatalf("resolution source = %q, want %q", result.Resolution.ResolutionSource, targeting.SourceAlias)
	}
	if result.Message == nil || result.Message.MessageID != "m_123" {
		t.Fatalf("message = %#v, want explicit sent message ref", result.Message)
	}
}

func TestSendChannelServicePrefersAliasChannelIDWhenAliasNameIsStale(t *testing.T) {
	t.Parallel()

	repository := &stubChannelSendRepository{
		getChannel: discovery.Conversation{
			Kind:         discovery.ConversationKindChannel,
			ChannelID:    "c_123",
			ChannelName:  "bot-renamed",
			DisplayLabel: "#bot-renamed",
		},
		sendResult: messaging.SourceMessage{ID: "m_123"},
	}
	service := messaging.SendChannelService{
		Repository: repository,
		Targets: stubChannelTargetResolver{
			result: targeting.ResolutionResult{
				Input:            "deploys",
				InputKind:        "target",
				SelectedInput:    "c_123",
				ResolutionSource: targeting.SourceAlias,
				Status:           targeting.StatusResolved,
				Selected: targeting.ResolvedTarget{
					Kind:         targeting.TargetChannel,
					ChannelID:    "c_123",
					ChannelName:  "bot",
					DisplayLabel: "#bot",
				},
			},
		},
	}

	_, err := service.Send(context.Background(), messaging.SendChannelRequest{
		Target: "deploys",
		Text:   "deploy complete",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.lastSelector.ChannelID != "c_123" || repository.lastSelector.ChannelName != "" {
		t.Fatalf("lastSelector = %#v, want channelId-only selector", repository.lastSelector)
	}
}

func TestSendChannelServiceRejectsAmbiguousTarget(t *testing.T) {
	t.Parallel()

	service := messaging.SendChannelService{
		Repository: &stubChannelSendRepository{},
		Targets: stubChannelTargetResolver{
			result: targeting.ResolutionResult{
				Status: targeting.StatusAmbiguous,
				Matches: []targeting.ResolvedTarget{
					{Kind: targeting.TargetChannel, ChannelID: "c_1", ChannelName: "bot"},
					{Kind: targeting.TargetChannel, ChannelID: "c_2", ChannelName: "bot-ops"},
				},
			},
		},
	}

	_, err := service.Send(context.Background(), messaging.SendChannelRequest{
		Target: "bot",
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want ambiguous target failure")
	}

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeTargetAmbiguous {
		t.Fatalf("code = %q, want %q", appErr.Code, coreerrors.CodeTargetAmbiguous)
	}
}

func TestSendChannelServiceAllowsMissingMessageIDFromRemoteResponse(t *testing.T) {
	t.Parallel()

	repository := &stubChannelSendRepository{
		conversations: []discovery.Conversation{
			{Kind: discovery.ConversationKindChannel, ConversationID: "c_123", ChannelID: "c_123", ChannelName: "bot", DisplayLabel: "#bot"},
		},
		sendResult: messaging.SourceMessage{},
	}
	service := messaging.SendChannelService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.SendChannelRequest{
		Channel: messaging.ChannelSelector{ChannelID: "c_123"},
		Text:    "hello",
	})
	if err != nil {
		t.Fatalf("Send() error = %v, want nil", err)
	}
	if result.Message != nil {
		t.Fatalf("message = %#v, want nil when upstream omits message ID", result.Message)
	}
}

func TestSendChannelPreviewRenderHumanMentionsNoMutation(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	err := (messaging.SendChannelResult{
		Preview: true,
		Target: targeting.ResolvedTarget{
			Kind:        targeting.TargetChannel,
			ChannelName: "bot",
		},
		Text: "hello",
	}).RenderHuman(&output)
	if err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
	if !strings.Contains(output.String(), "No remote mutation performed.") {
		t.Fatalf("RenderHuman() output = %q, want preview no-mutation notice", output.String())
	}
}

func TestSendChannelServiceRejectsWrongSelectorType(t *testing.T) {
	t.Parallel()

	repository := &stubChannelSendRepository{
		conversations: []discovery.Conversation{
			{Kind: discovery.ConversationKindChannel, ConversationID: "c_123", ChannelID: "c_123", ChannelName: "bot", DisplayLabel: "#bot"},
		},
	}
	service := messaging.SendChannelService{Repository: repository}

	_, err := service.Send(context.Background(), messaging.SendChannelRequest{
		Channel: messaging.ChannelSelector{ChannelID: "bot"},
		Text:    "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want wrong-selector-type rejection")
	}
	appErr := assertChannelAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
	if got := appErr.Details["inputKind"]; got != "channelId" {
		t.Fatalf("details.inputKind = %#v, want channelId", got)
	}
	if repository.sendCalls != 0 {
		t.Fatalf("SendChannelMessage() calls = %d, want 0", repository.sendCalls)
	}
}

func TestSendChannelServiceDoesNotSubstringMatchExplicitChannelName(t *testing.T) {
	t.Parallel()

	repository := &stubChannelSendRepository{
		conversations: []discovery.Conversation{
			{Kind: discovery.ConversationKindChannel, ConversationID: "c_456", ChannelID: "c_456", ChannelName: "bot-dev", DisplayLabel: "#bot-dev"},
		},
	}
	service := messaging.SendChannelService{Repository: repository}

	_, err := service.Send(context.Background(), messaging.SendChannelRequest{
		Channel: messaging.ChannelSelector{ChannelName: "bot"},
		Text:    "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want exact-match failure")
	}
	appErr := assertChannelAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
	if got := appErr.Details["input"]; got != "bot" {
		t.Fatalf("details.input = %#v, want bot", got)
	}
	if repository.sendCalls != 0 {
		t.Fatalf("SendChannelMessage() calls = %d, want 0", repository.sendCalls)
	}
}

func assertChannelAppError(t *testing.T, err error, wantCode coreerrors.Code, wantStage coreerrors.Stage) *coreerrors.Error {
	t.Helper()
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != wantCode || appErr.Stage != wantStage {
		t.Fatalf("error = %#v, want %s/%s", appErr, wantCode, wantStage)
	}
	return appErr
}
