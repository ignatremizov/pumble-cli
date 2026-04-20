package messaging_test

import (
	"context"
	"testing"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type stubDirectMessageGroupRepository struct {
	users      []discovery.User
	sendCalls  int
	lastKind   string
	lastInputs []string
	lastTarget targeting.ResolvedTarget
	lastText   string
	sendErr    error
	listErr    error
}

func (repository *stubDirectMessageGroupRepository) ListUsers(context.Context) ([]discovery.User, error) {
	if repository.listErr != nil {
		return nil, repository.listErr
	}
	return repository.users, nil
}

func (repository *stubDirectMessageGroupRepository) SendDirectMessageGroup(_ context.Context, inputKind string, inputs []string, target targeting.ResolvedTarget, text string) error {
	repository.sendCalls++
	repository.lastKind = inputKind
	repository.lastInputs = append([]string(nil), inputs...)
	repository.lastTarget = target
	repository.lastText = text
	return repository.sendErr
}

func TestDirectMessageGroupServicePreviewValidatesAndDoesNotSend(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageGroupRepository{
		users: []discovery.User{
			{ID: "u_1", Email: "ann@example.com", Name: "Ann Morrison"},
			{ID: "u_2", Email: "ben@example.com", Name: "Ben Carter"},
		},
	}
	service := messaging.DirectMessageGroupService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		Emails:  []string{" ANN@example.com ", "ben@example.com"},
		Text:    "team sync in 10",
		Preview: true,
		Actor:   targeting.ParticipantRef{UserID: "u_self", Email: "self@example.com"},
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 0 {
		t.Fatalf("SendDirectMessageGroup() calls = %d, want 0 in preview", repository.sendCalls)
	}
	if result.InputKind != "email" {
		t.Fatalf("inputKind = %q, want %q", result.InputKind, "email")
	}
	if len(result.Inputs) != 2 || result.Inputs[0] != "ann@example.com" {
		t.Fatalf("inputs = %#v, want normalized email inputs", result.Inputs)
	}
	if len(result.Target.Participants) != 2 {
		t.Fatalf("participants = %d, want 2", len(result.Target.Participants))
	}
	if result.Target.Participants[0].UserID == "" {
		t.Fatalf("participants[0] = %#v, want visible-user enrichment", result.Target.Participants[0])
	}
}

func TestDirectMessageGroupServiceLiveSendUsesHomogeneousUserIDInputs(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageGroupRepository{
		users: []discovery.User{
			{ID: "u_1", Email: "ann@example.com", Name: "Ann Morrison"},
			{ID: "u_2", Email: "ben@example.com", Name: "Ben Carter"},
		},
	}
	service := messaging.DirectMessageGroupService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		UserIDs: []string{"u_1", "u_2"},
		Text:    "hello group",
		Actor:   targeting.ParticipantRef{UserID: "u_self"},
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendDirectMessageGroup() calls = %d, want 1", repository.sendCalls)
	}
	if repository.lastKind != "userId" {
		t.Fatalf("lastKind = %q, want %q", repository.lastKind, "userId")
	}
	if len(repository.lastInputs) != 2 || repository.lastInputs[1] != "u_2" {
		t.Fatalf("lastInputs = %#v, want exact user IDs", repository.lastInputs)
	}
	if repository.lastText != "hello group" {
		t.Fatalf("lastText = %q, want %q", repository.lastText, "hello group")
	}
	if result.Target.Kind != targeting.TargetDMGroup {
		t.Fatalf("target.kind = %q, want %q", result.Target.Kind, targeting.TargetDMGroup)
	}
}

func TestDirectMessageGroupServiceRejectsMixedIdentifierTypes(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageGroupService{}
	_, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		Emails:  []string{"ann@example.com"},
		UserIDs: []string{"u_2"},
		Text:    "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want mixed-input rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestDirectMessageGroupServiceRejectsDuplicatesAfterNormalization(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageGroupService{}
	_, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		Emails: []string{"ANN@example.com", "ann@example.com"},
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want duplicate rejection")
	}

	appErr := assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
	if got := appErr.Details["recipient"]; got != "ann@example.com" {
		t.Fatalf("details.recipient = %#v, want normalized duplicate email", got)
	}
}

func TestDirectMessageGroupServiceRejectsSelfRecipient(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageGroupService{
		Repository: &stubDirectMessageGroupRepository{
			users: []discovery.User{
				{ID: "u_1", Email: "ann@example.com", Name: "Ann Morrison"},
				{ID: "u_2", Email: "ben@example.com", Name: "Ben Carter"},
			},
		},
	}

	_, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		Emails: []string{"ann@example.com", "ben@example.com"},
		Text:   "hello",
		Actor:  targeting.ParticipantRef{UserID: "u_1", Email: "ann@example.com"},
	})
	if err == nil {
		t.Fatal("Send() error = nil, want self-recipient rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestDirectMessageGroupServiceRejectsInvalidRecipient(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageGroupService{}
	_, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		UserIDs: []string{"not-a-user-id", "u_2"},
		Text:    "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want invalid-recipient rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestDirectMessageGroupServiceAcceptsOpaqueUserIDs(t *testing.T) {
	t.Parallel()

	repository := &stubDirectMessageGroupRepository{}
	service := messaging.DirectMessageGroupService{Repository: repository}

	result, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		UserIDs: []string{"user_owner", "user_bot"},
		Text:    "hello",
		Actor:   targeting.ParticipantRef{UserID: "u_self"},
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if repository.sendCalls != 1 {
		t.Fatalf("SendDirectMessageGroup() calls = %d, want 1", repository.sendCalls)
	}
	if got := result.Target.Participants[0].UserID; got != "user_owner" {
		t.Fatalf("first participant userId = %q, want opaque upstream ID", got)
	}
}

func TestDirectMessageGroupServiceRejectsChannelShapedExplicitUserIDs(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageGroupService{Repository: &stubDirectMessageGroupRepository{}}

	_, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		UserIDs: []string{"c_123", "user_owner"},
		Text:    "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want invalid explicit user-id rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestDirectMessageGroupServiceRejectsBlankRecipients(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageGroupService{}

	_, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		Emails: []string{"ann@example.com", "   "},
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want blank-recipient rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageConfig)
}

func TestDirectMessageGroupServiceAllowsEmailSelfProtectionWhenActorEmailIsKnownAndUserLookupFails(t *testing.T) {
	t.Parallel()

	service := messaging.DirectMessageGroupService{
		Repository: &stubDirectMessageGroupRepository{
			listErr: context.DeadlineExceeded,
		},
	}

	result, err := service.Send(context.Background(), messaging.DirectMessageGroupRequest{
		Emails: []string{"self@example.com", "other@example.com"},
		Text:   "hello",
		Actor:  targeting.ParticipantRef{UserID: "u_self", Email: "caller@example.com"},
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if result.Target.Participants[0].Email != "self@example.com" {
		t.Fatalf("participants = %#v, want email recipients preserved", result.Target.Participants)
	}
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
