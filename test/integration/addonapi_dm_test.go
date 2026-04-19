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

func TestAddonClientDirectMessageEndpointsFollowDocumentedContract(t *testing.T) {
	t.Parallel()

	var dmUserBodies []map[string]any
	var dmGroupBodies []map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("ApiKey"); got != "test-key" {
			t.Fatalf("ApiKey header = %q, want %q", got, "test-key")
		}

		switch r.URL.Path {
		case "/dmUser":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("Decode(dmUser body) error = %v", err)
			}
			dmUserBodies = append(dmUserBodies, body)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case "/dmGroup":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("Decode(dmGroup body) error = %v", err)
			}
			dmGroupBodies = append(dmGroupBodies, body)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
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

	if err := client.SendDirectMessage(context.Background(), targeting.ResolvedTarget{
		Kind:   targeting.TargetUser,
		UserID: "u_1",
		Email:  "ann@example.com",
	}, "hello by id"); err != nil {
		t.Fatalf("SendDirectMessage(userId) error = %v", err)
	}

	if err := client.SendDirectMessage(context.Background(), targeting.ResolvedTarget{
		Kind:  targeting.TargetUser,
		Email: "ben@example.com",
	}, "hello by email"); err != nil {
		t.Fatalf("SendDirectMessage(email) error = %v", err)
	}

	if err := client.SendDirectMessageGroup(context.Background(), "email", []string{"ann@example.com", "ben@example.com"}, targeting.ResolvedTarget{}, "group by email"); err != nil {
		t.Fatalf("SendDirectMessageGroup(email) error = %v", err)
	}

	if err := client.SendDirectMessageGroup(context.Background(), "userId", []string{"u_1", "u_2"}, targeting.ResolvedTarget{}, "group by userId"); err != nil {
		t.Fatalf("SendDirectMessageGroup(userId) error = %v", err)
	}

	if len(dmUserBodies) != 2 {
		t.Fatalf("dmUser request count = %d, want 2", len(dmUserBodies))
	}
	if got := dmUserBodies[0]["userId"]; got != "u_1" {
		t.Fatalf("first dmUser body userId = %#v, want %q", got, "u_1")
	}
	if _, exists := dmUserBodies[0]["email"]; exists {
		t.Fatalf("first dmUser body unexpectedly included email: %#v", dmUserBodies[0])
	}
	if got := dmUserBodies[1]["email"]; got != "ben@example.com" {
		t.Fatalf("second dmUser body email = %#v, want %q", got, "ben@example.com")
	}
	if _, exists := dmUserBodies[1]["userId"]; exists {
		t.Fatalf("second dmUser body unexpectedly included userId: %#v", dmUserBodies[1])
	}

	if len(dmGroupBodies) != 2 {
		t.Fatalf("dmGroup request count = %d, want 2", len(dmGroupBodies))
	}
	if got := dmGroupBodies[0]["text"]; got != "group by email" {
		t.Fatalf("first dmGroup body text = %#v, want %q", got, "group by email")
	}
	if got, ok := dmGroupBodies[0]["emails"].([]any); !ok || len(got) != 2 || got[0] != "ann@example.com" || got[1] != "ben@example.com" {
		t.Fatalf("first dmGroup body emails = %#v, want two emails", dmGroupBodies[0]["emails"])
	}
	if _, exists := dmGroupBodies[0]["userIds"]; exists {
		t.Fatalf("first dmGroup body unexpectedly included userIds: %#v", dmGroupBodies[0])
	}
	if got, ok := dmGroupBodies[1]["userIds"].([]any); !ok || len(got) != 2 || got[0] != "u_1" || got[1] != "u_2" {
		t.Fatalf("second dmGroup body userIds = %#v, want two userIds", dmGroupBodies[1]["userIds"])
	}
	if _, exists := dmGroupBodies[1]["emails"]; exists {
		t.Fatalf("second dmGroup body unexpectedly included emails: %#v", dmGroupBodies[1])
	}
}

func TestAddonClientDirectMessageRemoteFailuresStayStructured(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "dm disabled", http.StatusForbidden)
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	err := client.SendDirectMessageGroup(context.Background(), "email", []string{"ann@example.com", "ben@example.com"}, targeting.ResolvedTarget{}, "hello")
	if err == nil {
		t.Fatal("SendDirectMessageGroup() error = nil, want structured remote failure")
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
	if body, _ := appErr.Details["body"].(string); !strings.Contains(body, "dm disabled") {
		t.Fatalf("details.body = %#v, want upstream body text", appErr.Details["body"])
	}
}
