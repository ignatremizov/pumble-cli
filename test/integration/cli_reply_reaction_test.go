package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/cli"
	"github.com/ignat/pumble-cli/internal/core/auth"
)

func TestCLIMessageReplyReturnsConcreteCommandIdentifier(t *testing.T) {
	t.Parallel()

	var replyBody map[string]any
	var fetchMessageQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			_, _ = w.Write([]byte(`{"channel":{"id":"c_123","name":"bot","channelType":"PUBLIC"}}`))
			return
		case "/fetchMessage":
			fetchMessageQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"id":"m_root","channelId":"c_123","text":"root","threadRootInfo":{"repliesCount":0}}`))
			return
		case "/sendReply":
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&replyBody); err != nil {
			t.Fatalf("Decode(sendReply body) error = %v", err)
		}
		_, _ = w.Write([]byte(`{"id":"m_reply","channelId":"c_123","threadReplyInfo":{"threadRootId":"m_root"}}`))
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
		"message", "reply",
		"--channel-id", "c_123",
		"--message-id", "m_root",
		"--text", "ship it",
		"--json",
	}, cli.IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}

	if got := replyBody["messageId"]; got != "m_root" {
		t.Fatalf("reply body messageId = %#v, want %q", got, "m_root")
	}
	if got := replyBody["channelId"]; got != "c_123" {
		t.Fatalf("reply body channelId = %#v, want %q", got, "c_123")
	}
	if got := replyBody["text"]; got != "ship it" {
		t.Fatalf("reply body text = %#v, want %q", got, "ship it")
	}
	if fetchMessageQuery != "channelId=c_123&messageId=m_root" {
		t.Fatalf("fetchMessage query = %q, want canonical channelId/messageId", fetchMessageQuery)
	}

	var envelope struct {
		Command string `json:"command"`
		Mode    string `json:"mode"`
		Data    struct {
			Message struct {
				MessageID string `json:"messageId"`
				ChannelID string `json:"channelId"`
			} `json:"message"`
			Reply *struct {
				MessageID           string `json:"messageId"`
				ThreadRootMessageID string `json:"threadRootMessageId"`
			} `json:"reply"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message reply" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message reply")
	}
	if envelope.Mode != "live" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "live")
	}
	if envelope.Data.Message.MessageID != "m_root" || envelope.Data.Message.ChannelID != "c_123" {
		t.Fatalf("message = %#v, want acted-on message ref", envelope.Data.Message)
	}
	if envelope.Data.Reply == nil || envelope.Data.Reply.MessageID != "m_reply" || envelope.Data.Reply.ThreadRootMessageID != "m_root" {
		t.Fatalf("reply = %#v, want created reply ref", envelope.Data.Reply)
	}
}

func TestCLIReactionRemovePreviewReturnsConcreteCommandIdentifier(t *testing.T) {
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
		"reaction", "remove",
		"--channel-id", "c_123",
		"--message-id", "m_123",
		"--emoji", ":wave:",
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
			Action  string `json:"action"`
			Emoji   string `json:"emoji"`
			Message struct {
				MessageID string `json:"messageId"`
				ChannelID string `json:"channelId"`
			} `json:"message"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "reaction remove" {
		t.Fatalf("command = %q, want %q", envelope.Command, "reaction remove")
	}
	if envelope.Mode != "preview" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "preview")
	}
	if envelope.Data.Action != "remove" || envelope.Data.Emoji != ":wave:" {
		t.Fatalf("data = %#v, want remove/:wave:", envelope.Data)
	}
	if envelope.Data.Message.MessageID != "m_123" || envelope.Data.Message.ChannelID != "c_123" {
		t.Fatalf("message = %#v, want explicit message reference", envelope.Data.Message)
	}
	if fetchMessageQuery != "channelId=c_123&messageId=m_123" {
		t.Fatalf("fetchMessage query = %q, want canonical channelId/messageId", fetchMessageQuery)
	}
}
