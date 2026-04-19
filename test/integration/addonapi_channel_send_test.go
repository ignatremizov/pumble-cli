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
	"github.com/ignat/pumble-cli/internal/core/messaging"
)

func TestAddonClientChannelSendFollowsDocumentedContract(t *testing.T) {
	t.Parallel()

	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("ApiKey"); got != "test-key" {
			t.Fatalf("ApiKey header = %q, want %q", got, "test-key")
		}
		if r.URL.Path != "/sendMessage" {
			t.Fatalf("path = %q, want %q", r.URL.Path, "/sendMessage")
		}

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("Decode(sendMessage body) error = %v", err)
		}
		bodies = append(bodies, body)

		if len(bodies) == 1 {
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"m_456","channelId":"c_456"}`))
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	first, err := client.SendChannelMessage(context.Background(), messaging.ChannelSelector{ChannelName: "bot"}, "hello by name")
	if err != nil {
		t.Fatalf("SendChannelMessage(channelName) error = %v", err)
	}
	second, err := client.SendChannelMessage(context.Background(), messaging.ChannelSelector{ChannelID: "c_456"}, "hello by id")
	if err != nil {
		t.Fatalf("SendChannelMessage(channelId) error = %v", err)
	}

	if first.ID != "m_123" || second.ID != "m_456" {
		t.Fatalf("responses = %#v / %#v, want explicit message IDs", first, second)
	}
	if len(bodies) != 2 {
		t.Fatalf("request count = %d, want 2", len(bodies))
	}
	if got := bodies[0]["channel"]; got != "bot" {
		t.Fatalf("first body channel = %#v, want %q", got, "bot")
	}
	if _, exists := bodies[0]["channelId"]; exists {
		t.Fatalf("first body unexpectedly included channelId: %#v", bodies[0])
	}
	if got := bodies[1]["channelId"]; got != "c_456" {
		t.Fatalf("second body channelId = %#v, want %q", got, "c_456")
	}
	if _, exists := bodies[1]["channel"]; exists {
		t.Fatalf("second body unexpectedly included channel: %#v", bodies[1])
	}
}

func TestAddonClientChannelSendRemoteFailureStaysStructured(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "send disabled", http.StatusForbidden)
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	_, err := client.SendChannelMessage(context.Background(), messaging.ChannelSelector{ChannelName: "bot"}, "hello")
	if err == nil {
		t.Fatal("SendChannelMessage() error = nil, want structured remote failure")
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
	if body, _ := appErr.Details["body"].(string); !strings.Contains(body, "send disabled") {
		t.Fatalf("details.body = %#v, want upstream body text", appErr.Details["body"])
	}
}
