package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/cli"
	"github.com/ignat/pumble-cli/internal/core/auth"
	"github.com/ignat/pumble-cli/internal/core/messaging"
)

func TestAddonClientThreadFetchUsesDocumentedEndpoints(t *testing.T) {
	t.Parallel()

	var fetchMessageQuery string
	var fetchRepliesQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fetchMessage":
			fetchMessageQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"id":"m_root","channelId":"c_123","text":"root"}`))
		case "/fetchThreadReplies":
			fetchRepliesQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`[{"id":"m_reply","channelId":"c_123","text":"reply","threadReplyInfo":{"threadRootId":"m_root"}}]`))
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

	root, err := client.FetchMessage(context.Background(), messaging.ChannelSelector{ChannelID: "c_123"}, "m_root")
	if err != nil {
		t.Fatalf("FetchMessage() error = %v", err)
	}
	replies, err := client.FetchThreadReplies(context.Background(), messaging.ChannelSelector{ChannelName: "bot"}, "m_root", 25)
	if err != nil {
		t.Fatalf("FetchThreadReplies() error = %v", err)
	}

	if root.ID != "m_root" {
		t.Fatalf("root.ID = %q, want %q", root.ID, "m_root")
	}
	if len(replies) != 1 || replies[0].ID != "m_reply" {
		t.Fatalf("replies = %#v, want one reply", replies)
	}
	if fetchMessageQuery != "channelId=c_123&messageId=m_root" {
		t.Fatalf("fetchMessage query = %q, want channelId/messageId", fetchMessageQuery)
	}
	if fetchRepliesQuery != "channel=bot&limit=25&rootMessageId=m_root" {
		t.Fatalf("fetchThreadReplies query = %q, want channel/limit/rootMessageId", fetchRepliesQuery)
	}
}

func TestCLIThreadGetReturnsConcreteCommandIdentifier(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			_, _ = w.Write([]byte(`{"channel":{"id":"c_123","name":"bot","channelType":"PUBLIC"}}`))
		case "/fetchMessage":
			_, _ = w.Write([]byte(`{"id":"m_root","channelId":"c_123","author":"u_1","text":"root","timestampMilli":20,"threadRootInfo":{"repliesCount":1}}`))
		case "/fetchThreadReplies":
			_, _ = w.Write([]byte(`[{"id":"m_reply","channelId":"c_123","author":"u_1","text":"reply","timestampMilli":30,"threadReplyInfo":{"threadRootId":"m_root"}}]`))
		case "/listUsers":
			_, _ = w.Write([]byte(`[{"id":"u_1","email":"ann@example.com","name":"Ann Morrison"}]`))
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
		"thread", "get",
		"--channel-name", "bot",
		"--message-id", "m_root",
		"--json",
	}, cli.IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Mode    string `json:"mode"`
		Data    struct {
			Root struct {
				Ref struct {
					MessageID string `json:"messageId"`
				} `json:"ref"`
			} `json:"root"`
			Replies []struct {
				Ref struct {
					ThreadRootMessageID string `json:"threadRootMessageId"`
				} `json:"ref"`
			} `json:"replies"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "thread get" {
		t.Fatalf("command = %q, want %q", envelope.Command, "thread get")
	}
	if envelope.Mode != "inspect" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "inspect")
	}
	if envelope.Data.Root.Ref.MessageID != "m_root" {
		t.Fatalf("root.ref.messageId = %q, want %q", envelope.Data.Root.Ref.MessageID, "m_root")
	}
	if len(envelope.Data.Replies) != 1 || envelope.Data.Replies[0].Ref.ThreadRootMessageID != "m_root" {
		t.Fatalf("replies = %#v, want one reply tied to m_root", envelope.Data.Replies)
	}
}
