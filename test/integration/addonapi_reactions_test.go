package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/core/auth"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func TestAddonClientReactionsFollowDocumentedContracts(t *testing.T) {
	t.Parallel()

	addBodies := make([]map[string]any, 0, 1)
	removeQueries := make([]string, 0, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/addReaction":
			if r.Method != http.MethodPost {
				t.Fatalf("method = %q, want %q", r.Method, http.MethodPost)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("Decode(addReaction body) error = %v", err)
			}
			addBodies = append(addBodies, body)
			w.WriteHeader(http.StatusOK)
		case "/removeReaction":
			if r.Method != http.MethodDelete {
				t.Fatalf("method = %q, want %q", r.Method, http.MethodDelete)
			}
			removeQueries = append(removeQueries, r.URL.RawQuery)
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	messageRef := targeting.MessageReference{
		MessageID:        "m_123",
		ConversationKind: "channel",
		ChannelID:        "c_123",
	}
	if err := client.AddReaction(context.Background(), messageRef, ":wave:"); err != nil {
		t.Fatalf("AddReaction() error = %v", err)
	}
	if err := client.RemoveReaction(context.Background(), messageRef, ":wave:"); err != nil {
		t.Fatalf("RemoveReaction() error = %v", err)
	}

	if len(addBodies) != 1 {
		t.Fatalf("addBodies count = %d, want 1", len(addBodies))
	}
	if got := addBodies[0]["messageId"]; got != "m_123" {
		t.Fatalf("add body messageId = %#v, want %q", got, "m_123")
	}
	if got := addBodies[0]["channelId"]; got != "c_123" {
		t.Fatalf("add body channelId = %#v, want %q", got, "c_123")
	}
	if got := addBodies[0]["reaction"]; got != ":wave:" {
		t.Fatalf("add body reaction = %#v, want %q", got, ":wave:")
	}
	if len(removeQueries) != 1 {
		t.Fatalf("removeQueries count = %d, want 1", len(removeQueries))
	}
	if got := removeQueries[0]; got != "channelId=c_123&messageId=m_123&reaction=%3Awave%3A" {
		t.Fatalf("remove raw query = %q, want encoded channelId/messageId/reaction", got)
	}
}

func TestAddonClientRemoveReactionRemoteFailureStaysStructured(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "reaction was not present", http.StatusForbidden)
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	err := client.RemoveReaction(context.Background(), targeting.MessageReference{
		MessageID:        "m_123",
		ConversationKind: "channel",
		ChannelID:        "c_123",
	}, ":wave:")
	if err == nil {
		t.Fatal("RemoveReaction() error = nil, want structured remote failure")
	}

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeRemoteFailure {
		t.Fatalf("code = %q, want %q", appErr.Code, coreerrors.CodeRemoteFailure)
	}
	if appErr.Stage != coreerrors.StageRemote {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageRemote)
	}
	if got := appErr.Details["status"]; got != http.StatusForbidden {
		t.Fatalf("details.status = %#v, want %d", got, http.StatusForbidden)
	}
	if body, _ := appErr.Details["body"].(string); !strings.Contains(body, "reaction was not present") {
		t.Fatalf("details.body = %#v, want upstream body text", appErr.Details["body"])
	}
}

func TestAddonClientReactionsRejectMissingChannelContext(t *testing.T) {
	t.Parallel()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: "https://example.invalid",
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	err := client.AddReaction(context.Background(), targeting.MessageReference{MessageID: "m_123"}, ":wave:")
	if err == nil {
		t.Fatal("AddReaction() error = nil, want missing-channel rejection")
	}
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr.Code != coreerrors.CodeCLIInvalid || appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("AddReaction() error = %#v, want cli_invalid/resolution", err)
	}

	err = client.RemoveReaction(context.Background(), targeting.MessageReference{MessageID: "m_123"}, ":wave:")
	if err == nil {
		t.Fatal("RemoveReaction() error = nil, want missing-channel rejection")
	}
	if !coreerrors.As(err, &appErr) || appErr.Code != coreerrors.CodeCLIInvalid || appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("RemoveReaction() error = %#v, want cli_invalid/resolution", err)
	}
}
