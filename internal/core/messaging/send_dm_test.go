package messaging_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type stubDirectMessageRepository struct {
	users      []discovery.User
	sendCalls  int
	lastTarget targeting.ResolvedTarget
	lastText   string
	sendErr    error
	listErr    error
}

type stubResolvedDMTarget struct {
	result targeting.ResolutionResult
	err    error
}

func (resolver stubResolvedDMTarget) ResolveTargetInput(context.Context, string) (targeting.ResolutionResult, error) {
	if resolver.err != nil {
		return targeting.ResolutionResult{}, resolver.err
	}
	return resolver.result, nil
}

func (repository *stubDirectMessageRepository) ListUsers(context.Context) ([]discovery.User, error) {
	if repository.listErr != nil {
		return nil, repository.listErr
	}
	return repository.users, nil
}

func (repository *stubDirectMessageRepository) SendDirectMessage(_ context.Context, target targeting.ResolvedTarget, text string) error {
	repository.sendCalls++
	repository.lastTarget = target
	repository.lastText = text
	return repository.sendErr
}

func TestDirectMessageSelectorValidateRejectsMissingOrMixedSelectors(t *testing.T) {
	t.Parallel()

	tests := []messaging.DirectMessageSelector{
		{},
		{Email: "ann@example.com", Target: "ann"},
		{Email: "ann@example.com", UserID: "u_1"},
		{UserID: "u_1", Target: "ann"},
	}
	for _, selector := range tests {
		if err := selector.Validate(); err == nil {
			t.Fatalf("Validate() error = nil for selector %#v", selector)
		}
	}
}

func TestDirectMessageServicePreviewResolvesCanonicalRecipientWithoutSending(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageRepository{}
	service := messaging.DirectMessageService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Email: "Ann@example.com"},
		Text:      "hi @AnnMorrison",
		Preview:   true,
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 0 {
		t.Fatalf("SendDirectMessage() calls = %d, want 0 in preview", repository.sendCalls)
	}
	if !result.Preview {
		t.Fatal("result.Preview = false, want true")
	}
	if result.Resolution.ResolutionSource != targeting.SourceCanonical {
		t.Fatalf("resolution source = %q, want %q", result.Resolution.ResolutionSource, targeting.SourceCanonical)
	}
	if result.Target.Email != "ann@example.com" {
		t.Fatalf("target.email = %q, want normalized email", result.Target.Email)
	}
	if result.Text != "hi @AnnMorrison" {
		t.Fatalf("text = %q, want authored text preserved", result.Text)
	}
}

func TestDirectMessageServiceUsesLookupResolvedRecipientForLiveSend(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageRepository{
		users: []discovery.User{
			{ID: "u_1", Email: "ann@example.com", Name: "Ann Morrison"},
			{ID: "u_2", Email: "ben@example.com", Name: "Ben Carter"},
		},
	}
	service := messaging.DirectMessageService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "ann"},
		Text:      "hello",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendDirectMessage() calls = %d, want 1", repository.sendCalls)
	}
	if repository.lastTarget.UserID != "u_1" || repository.lastTarget.Email != "ann@example.com" {
		t.Fatalf("lastTarget = %#v, want resolved Ann target", repository.lastTarget)
	}
	if repository.lastText != "hello" {
		t.Fatalf("lastText = %q, want %q", repository.lastText, "hello")
	}
	if result.Resolution.ResolutionSource != targeting.SourceLookup {
		t.Fatalf("resolution source = %q, want %q", result.Resolution.ResolutionSource, targeting.SourceLookup)
	}
	if result.Target.DisplayLabel != "Ann Morrison <ann@example.com>" {
		t.Fatalf("displayLabel = %q, want enriched user label", result.Target.DisplayLabel)
	}
}

func TestDirectMessageServiceRevalidatesAliasResolvedRecipientAgainstVisibleUsers(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageRepository{
		users: []discovery.User{
			{ID: "u_new", Email: "ann@example.com", Name: "Ann Morrison"},
		},
	}
	service := messaging.DirectMessageService{
		Repository: repository,
		Targets: stubResolvedDMTarget{result: targeting.ResolutionResult{
			Status:           targeting.StatusResolved,
			ResolutionSource: targeting.SourceAlias,
			Input:            "ann",
			Selected: targeting.ResolvedTarget{
				Kind:         targeting.TargetUser,
				UserID:       "u_stale",
				Email:        "ann@example.com",
				DisplayLabel: "Ann Morrison",
			},
		}},
	}

	_, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "ann"},
		Text:      "hello",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendDirectMessage() calls = %d, want 1", repository.sendCalls)
	}
	if repository.lastTarget.UserID != "u_new" || repository.lastTarget.Email != "ann@example.com" {
		t.Fatalf("lastTarget = %#v, want visible canonical recipient", repository.lastTarget)
	}
}

func TestDirectMessageServicePreservesAliasResolvedRecipientWhenVisibleUserRefreshFails(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageRepository{listErr: context.DeadlineExceeded}
	service := messaging.DirectMessageService{
		Repository: repository,
		Targets: stubResolvedDMTarget{result: targeting.ResolutionResult{
			Status:           targeting.StatusResolved,
			ResolutionSource: targeting.SourceAlias,
			Input:            "ann",
			Selected: targeting.ResolvedTarget{
				Kind:         targeting.TargetUser,
				UserID:       "u_alias",
				Email:        "ann@example.com",
				DisplayLabel: "Ann Morrison",
			},
		}},
	}

	result, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "ann"},
		Text:      "hello",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendDirectMessage() calls = %d, want 1 with alias fallback", repository.sendCalls)
	}
	if repository.lastTarget.UserID != "u_alias" || repository.lastTarget.Email != "ann@example.com" {
		t.Fatalf("lastTarget = %#v, want alias-resolved canonical recipient", repository.lastTarget)
	}
	if result.Target.UserID != "u_alias" || result.Target.Email != "ann@example.com" {
		t.Fatalf("result.Target = %#v, want alias-resolved canonical recipient", result.Target)
	}
}

func TestDirectMessageServicePreservesAliasResolvedRecipientWhenVisibleUserRefreshOmitsMatch(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageRepository{
		users: []discovery.User{
			{ID: "u_other", Email: "other@example.com", Name: "Other User"},
		},
	}
	service := messaging.DirectMessageService{
		Repository: repository,
		Targets: stubResolvedDMTarget{result: targeting.ResolutionResult{
			Status:           targeting.StatusResolved,
			ResolutionSource: targeting.SourceAlias,
			Input:            "ann",
			Selected: targeting.ResolvedTarget{
				Kind:         targeting.TargetUser,
				UserID:       "u_alias",
				Email:        "ann@example.com",
				DisplayLabel: "Ann Morrison",
			},
		}},
	}

	result, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "ann"},
		Text:      "hello",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendDirectMessage() calls = %d, want 1 with alias fallback", repository.sendCalls)
	}
	if repository.lastTarget.UserID != "u_alias" || repository.lastTarget.Email != "ann@example.com" {
		t.Fatalf("lastTarget = %#v, want alias-resolved canonical recipient", repository.lastTarget)
	}
	if result.Target.UserID != "u_alias" || result.Target.Email != "ann@example.com" {
		t.Fatalf("result.Target = %#v, want alias-resolved canonical recipient", result.Target)
	}
}

func TestDirectMessageServiceReturnsStructuredAmbiguousLookupFailure(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageService{
		Repository: &stubDirectMessageRepository{
			users: []discovery.User{
				{ID: "u_1", Email: "ann@example.com", Name: "Ann Morrison"},
				{ID: "u_2", Email: "ann.t@example.com", Name: "Ann Taylor"},
			},
		},
	}

	_, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "ann"},
		Text:      "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want ambiguous lookup failure")
	}

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeTargetAmbiguous {
		t.Fatalf("code = %q, want %q", appErr.Code, coreerrors.CodeTargetAmbiguous)
	}
	if appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageResolution)
	}
	matches, ok := appErr.Details["matches"].([]targeting.ResolvedTarget)
	if !ok || len(matches) != 2 {
		t.Fatalf("details.matches = %#v, want 2 resolved matches", appErr.Details["matches"])
	}
}

func TestDirectMessageServiceReturnsStructuredNotFoundFailure(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageService{
		Repository: &stubDirectMessageRepository{
			users: []discovery.User{{ID: "u_1", Email: "ann@example.com", Name: "Ann Morrison"}},
		},
	}

	_, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "ben"},
		Text:      "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want not-found failure")
	}

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeCLIInvalid {
		t.Fatalf("code = %q, want %q", appErr.Code, coreerrors.CodeCLIInvalid)
	}
	if appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageResolution)
	}
	if got := appErr.Details["input"]; got != "ben" {
		t.Fatalf("details.input = %#v, want %q", got, "ben")
	}
}

func TestDirectMessageServiceRejectsNonUserCanonicalTarget(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageService{}
	_, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "c_123"},
		Text:      "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want non-user target rejection")
	}
	if !strings.Contains(err.Error(), "resolve to a user") {
		t.Fatalf("error = %q, want user-target rejection", err.Error())
	}
}

func TestDirectMessageServiceAcceptsOpaqueExplicitUserID(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageRepository{}
	service := messaging.DirectMessageService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{UserID: "user_owner"},
		Text:      "hello",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendDirectMessage() calls = %d, want 1", repository.sendCalls)
	}
	if result.Target.UserID != "user_owner" {
		t.Fatalf("target = %#v, want opaque upstream userId", result.Target)
	}
}

func TestDirectMessageServiceAcceptsOpaqueCanonicalTargetUserID(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageRepository{}
	service := messaging.DirectMessageService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "user_owner"},
		Text:      "hello",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendDirectMessage() calls = %d, want 1", repository.sendCalls)
	}
	if got := result.Target.UserID; got != "user_owner" {
		t.Fatalf("target.userId = %q, want %q", got, "user_owner")
	}
}

func TestDirectMessageServiceEnrichesOpaqueCanonicalTargetUserIDFromVisibleUsers(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageRepository{
		users: []discovery.User{
			{ID: "user_owner", Email: "owner@example.com", Name: "Owner User"},
		},
	}
	service := messaging.DirectMessageService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{Target: "user_owner"},
		Text:      "hello",
		Preview:   true,
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if got := result.Target.UserID; got != "user_owner" {
		t.Fatalf("target.userId = %q, want %q", got, "user_owner")
	}
	if got := result.Target.Email; got != "owner@example.com" {
		t.Fatalf("target.email = %q, want %q", got, "owner@example.com")
	}
	if got := result.Target.DisplayLabel; got != "Owner User" {
		t.Fatalf("displayLabel = %q, want %q", got, "Owner User")
	}
}

func TestDirectMessageServiceRejectsChannelShapedExplicitUserID(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageService{Repository: &stubDirectMessageRepository{}}

	_, err := service.Send(context.Background(), messaging.DirectMessageRequest{
		Recipient: messaging.DirectMessageSelector{UserID: "c_123"},
		Text:      "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want invalid explicit user-id rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}
