package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/sessionapi"
	"github.com/ignat/pumble-cli/internal/core/auth"
)

func TestSessionAPIDownloadMetadataRepositoryUsesDocumentedAddonFetches(t *testing.T) {
	t.Parallel()

	var seenGetChannelQuery string
	var seenFetchMessageQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			seenGetChannelQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"channel":{"id":"c_123","name":"bot","channelType":"PUBLIC"}}`))
		case "/fetchMessage":
			seenFetchMessageQuery = r.URL.RawQuery
			if got := r.Header.Get("ApiKey"); got != "test-key" {
				t.Fatalf("ApiKey header = %q, want %q", got, "test-key")
			}
			payload := map[string]any{
				"id":        "m_123",
				"channelId": "c_123",
				"files": []map[string]any{
					{"id": "f_123", "name": "design.pdf", "path": "https://files.example/design.pdf"},
				},
			}
			if err := json.NewEncoder(w).Encode(payload); err != nil {
				t.Fatalf("Encode(fetchMessage response) error = %v", err)
			}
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
	repository := sessionapi.DownloadMetadataRepository{Addon: client}

	channel, err := repository.GetChannel(context.Background(), "", "bot")
	if err != nil {
		t.Fatalf("GetChannel() error = %v", err)
	}
	message, err := repository.FetchMessage(context.Background(), "c_123", "", "m_123")
	if err != nil {
		t.Fatalf("FetchMessage() error = %v", err)
	}

	if channel.ChannelID != "c_123" || channel.ChannelName != "bot" {
		t.Fatalf("channel = %#v, want canonical channel output", channel)
	}
	if message.ID != "m_123" || len(message.Files) != 1 {
		t.Fatalf("message = %#v, want file-bearing snapshot", message)
	}
	if seenGetChannelQuery != "channel=bot" {
		t.Fatalf("getChannel query = %q, want channel lookup", seenGetChannelQuery)
	}
	if seenFetchMessageQuery != "channelId=c_123&messageId=m_123" {
		t.Fatalf("fetchMessage query = %q, want canonical channel/message query", seenFetchMessageQuery)
	}
}
