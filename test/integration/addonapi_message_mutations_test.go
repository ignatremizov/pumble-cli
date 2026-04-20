package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/cli"
	"github.com/ignat/pumble-cli/internal/core/auth"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func TestAddonClientMessageMutationsFollowDocumentedContracts(t *testing.T) {
	t.Parallel()

	var editBody map[string]any
	var deleteQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/editMessage":
			if err := json.NewDecoder(r.Body).Decode(&editBody); err != nil {
				t.Fatalf("Decode(editMessage body) error = %v", err)
			}
			w.WriteHeader(http.StatusOK)
		case "/deleteMessage":
			deleteQuery = r.URL.RawQuery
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

	ref := targeting.MessageReference{
		MessageID:        "m_123",
		ConversationKind: "channel",
		ChannelID:        "c_123",
		ChannelName:      "bot",
	}
	if err := client.EditMessage(context.Background(), ref, "replacement"); err != nil {
		t.Fatalf("EditMessage() error = %v", err)
	}
	if err := client.DeleteMessage(context.Background(), ref); err != nil {
		t.Fatalf("DeleteMessage() error = %v", err)
	}

	if got := editBody["messageId"]; got != "m_123" {
		t.Fatalf("edit body messageId = %#v, want %q", got, "m_123")
	}
	if got := editBody["channelId"]; got != "c_123" {
		t.Fatalf("edit body channelId = %#v, want %q", got, "c_123")
	}
	if got := editBody["text"]; got != "replacement" {
		t.Fatalf("edit body text = %#v, want %q", got, "replacement")
	}
	if deleteQuery != "channelId=c_123&messageId=m_123" {
		t.Fatalf("delete query = %q, want channelId/messageId", deleteQuery)
	}
}

func TestAddonClientDeleteMessageRemoteFailureStaysStructured(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Failed to delete message", http.StatusForbidden)
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	err := client.DeleteMessage(context.Background(), targeting.MessageReference{
		MessageID:        "m_123",
		ConversationKind: "channel",
		ChannelID:        "c_123",
	})
	if err == nil {
		t.Fatal("DeleteMessage() error = nil, want structured remote failure")
	}

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeRemoteFailure || appErr.Stage != coreerrors.StageRemote {
		t.Fatalf("error = %#v, want remote failure", appErr)
	}
	if body, _ := appErr.Details["body"].(string); !strings.Contains(body, "Failed to delete message") {
		t.Fatalf("details.body = %#v, want upstream body", appErr.Details["body"])
	}
}

func TestAddonClientMessageMutationsRejectMissingChannelContext(t *testing.T) {
	t.Parallel()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: "https://example.invalid",
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	err := client.EditMessage(context.Background(), targeting.MessageReference{MessageID: "m_123"}, "replacement")
	if err == nil {
		t.Fatal("EditMessage() error = nil, want missing-channel rejection")
	}
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr.Code != coreerrors.CodeCLIInvalid || appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("EditMessage() error = %#v, want cli_invalid/resolution", err)
	}

	err = client.DeleteMessage(context.Background(), targeting.MessageReference{MessageID: "m_123"})
	if err == nil {
		t.Fatal("DeleteMessage() error = nil, want missing-channel rejection")
	}
	if !coreerrors.As(err, &appErr) || appErr.Code != coreerrors.CodeCLIInvalid || appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("DeleteMessage() error = %#v, want cli_invalid/resolution", err)
	}
}

func TestCLIMessageDeletePreviewReturnsConcreteCommandIdentifier(t *testing.T) {
	t.Parallel()

	var fetchMessageQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			_, _ = w.Write([]byte(`{"channel":{"id":"c_123","name":"bot","channelType":"PUBLIC"}}`))
		case "/fetchMessage":
			fetchMessageQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123","text":"root"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	configDir := t.TempDir()
	store := configstore.NewStore(configDir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		APIBaseURL:  server.URL,
		SavedAPIKey: "saved-key",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "delete",
		"--channel-id", "c_123",
		"--message-id", "m_123",
		"--preview",
		"--json",
	}, cli.IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Mode    string `json:"mode"`
		Data    struct {
			Message struct {
				MessageID string `json:"messageId"`
				ChannelID string `json:"channelId"`
			} `json:"message"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message delete" || envelope.Mode != "preview" {
		t.Fatalf("envelope = %#v, want message delete preview", envelope)
	}
	if envelope.Data.Message.MessageID != "m_123" || envelope.Data.Message.ChannelID != "c_123" {
		t.Fatalf("message = %#v, want explicit message ref", envelope.Data.Message)
	}
	if fetchMessageQuery != "channelId=c_123&messageId=m_123" {
		t.Fatalf("fetchMessage query = %q, want canonical channelId/messageId", fetchMessageQuery)
	}
}
