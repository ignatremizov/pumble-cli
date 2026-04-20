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
	"github.com/ignat/pumble-cli/internal/core/alias"
	"github.com/ignat/pumble-cli/internal/core/auth"
)

func TestCLIMessageSendChannelUsesAliasResolvedCanonicalChannelSelector(t *testing.T) {
	t.Parallel()

	var sendBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			writeJSON(t, w, []byte(`{"channel":{"id":"c_123","name":"bot","channelType":"PUBLIC","isArchived":false}}`))
		case "/sendMessage":
			if err := json.NewDecoder(r.Body).Decode(&sendBody); err != nil {
				t.Fatalf("Decode(sendMessage body) error = %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123"}`))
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
	if err := store.SaveAliases(context.Background(), alias.Catalog{
		Entries: []alias.Entry{
			{
				Alias:                "bot",
				Kind:                 alias.KindChannel,
				CanonicalChannelID:   "c_123",
				CanonicalChannelName: "bot",
				DisplayName:          "#bot",
			},
		},
	}); err != nil {
		t.Fatalf("SaveAliases() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-channel",
		"--target", "bot",
		"--text", "deploy complete",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}

	if got := sendBody["channelId"]; got != "c_123" {
		t.Fatalf("send body channelId = %#v, want %q", got, "c_123")
	}
	if _, exists := sendBody["channel"]; exists {
		t.Fatalf("send body unexpectedly included channel: %#v", sendBody)
	}
	if got := sendBody["text"]; got != "deploy complete" {
		t.Fatalf("send body text = %#v, want %q", got, "deploy complete")
	}

	var envelope struct {
		Command          string  `json:"command"`
		Mode             string  `json:"mode"`
		CredentialSource *string `json:"credentialSource"`
		Data             struct {
			Target struct {
				ChannelID   string `json:"channelId"`
				ChannelName string `json:"channelName"`
			} `json:"target"`
			Message *struct {
				MessageID string `json:"messageId"`
				ChannelID string `json:"channelId"`
			} `json:"message"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-channel" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message send-channel")
	}
	if envelope.Mode != "live" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "live")
	}
	if envelope.CredentialSource == nil || *envelope.CredentialSource != "saved" {
		t.Fatalf("credentialSource = %#v, want saved", envelope.CredentialSource)
	}
	if envelope.Data.Target.ChannelID != "c_123" || envelope.Data.Target.ChannelName != "bot" {
		t.Fatalf("target = %#v, want c_123/bot", envelope.Data.Target)
	}
	if envelope.Data.Message == nil || envelope.Data.Message.MessageID != "m_123" {
		t.Fatalf("message = %#v, want explicit sent message ref", envelope.Data.Message)
	}
}

func TestCLIMessageSendDMGroupRejectsDerivedSelfRecipientBeforeRemoteMutation(t *testing.T) {
	t.Parallel()

	dmGroupCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			_, _ = w.Write([]byte(`[
				{"id":"u_self","email":"self@example.com","name":"Self User"},
				{"id":"u_2","email":"ben@example.com","name":"Ben Carter"},
				{"id":"u_3","email":"cam@example.com","name":"Cam Lee"}
			]`))
		case "/listChannels":
			_, _ = w.Write([]byte(`[
				{"channel":{"id":"dm_1","name":"","channelType":"DIRECT","isArchived":false},"users":["u_self","u_2"]},
				{"channel":{"id":"group_1","name":"","channelType":"GROUP_DIRECT","isArchived":false},"users":["u_self","u_3"]}
			]`))
		case "/dmGroup":
			dmGroupCalls++
			_, _ = w.Write([]byte(`{}`))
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
		"message", "send-dm-group",
		"--user-id", "u_self",
		"--user-id", "u_2",
		"--text", "hello",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4; stderr=%q", exitCode, stderr.String())
	}
	if dmGroupCalls != 0 {
		t.Fatalf("dmGroup calls = %d, want 0 after local self-recipient rejection", dmGroupCalls)
	}

	var envelope struct {
		Command          string  `json:"command"`
		Mode             string  `json:"mode"`
		CredentialSource *string `json:"credentialSource"`
		Error            struct {
			Code    string         `json:"code"`
			Stage   string         `json:"stage"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-dm-group" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message send-dm-group")
	}
	if envelope.Mode != "live" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "live")
	}
	if envelope.CredentialSource == nil || *envelope.CredentialSource != "saved" {
		t.Fatalf("credentialSource = %#v, want saved", envelope.CredentialSource)
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "resolution" {
		t.Fatalf("error = %#v, want cli_invalid/resolution", envelope.Error)
	}
}

func TestCLIMessageSendDMGroupPreviewRejectsDerivedSelfRecipientBeforeRemoteMutation(t *testing.T) {
	t.Parallel()

	dmGroupCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			_, _ = w.Write([]byte(`[
				{"id":"u_self","email":"self@example.com","name":"Self User"},
				{"id":"u_2","email":"ben@example.com","name":"Ben Carter"},
				{"id":"u_3","email":"cam@example.com","name":"Cam Lee"}
			]`))
		case "/listChannels":
			_, _ = w.Write([]byte(`[
				{"channel":{"id":"dm_1","name":"","channelType":"DIRECT","isArchived":false},"users":["u_self","u_2"]},
				{"channel":{"id":"group_1","name":"","channelType":"GROUP_DIRECT","isArchived":false},"users":["u_self","u_3"]}
			]`))
		case "/dmGroup":
			dmGroupCalls++
			_, _ = w.Write([]byte(`{}`))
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
	exitCode := cli.Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-dm-group",
		"--user-id", "u_self",
		"--user-id", "u_2",
		"--text", "hello",
		"--preview",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4", exitCode)
	}
	if dmGroupCalls != 0 {
		t.Fatalf("dmGroup calls = %d, want 0 after preview self-recipient rejection", dmGroupCalls)
	}
}

func TestCLIMessageSendDMAliasWrongKindFailsBeforeCredentialLookup(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	store := configstore.NewStore(configDir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveAliases(context.Background(), alias.Catalog{
		Entries: []alias.Entry{
			{
				Alias:                "ops",
				Kind:                 alias.KindChannel,
				CanonicalChannelID:   "c_123",
				CanonicalChannelName: "ops",
				DisplayName:          "#ops",
			},
		},
	}); err != nil {
		t.Fatalf("SaveAliases() error = %v", err)
	}

	var stdout bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-dm",
		"--target", "ops",
		"--text", "hello",
		"--preview",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want local failure", exitCode)
	}

	var envelope struct {
		CredentialSource *string `json:"credentialSource"`
		Error            struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.CredentialSource != nil {
		t.Fatalf("credentialSource = %#v, want nil because alias validation should fail before credential lookup", envelope.CredentialSource)
	}
	if envelope.Error.Stage != "resolution" {
		t.Fatalf("error.stage = %q, want resolution", envelope.Error.Stage)
	}
	switch envelope.Error.Code {
	case "cli_invalid", "target_ambiguous":
	default:
		t.Fatalf("error.code = %q, want local target validation failure", envelope.Error.Code)
	}
}

func TestCLIMessageSendChannelAliasDoesNotFallbackToFuzzyVisibleLookup(t *testing.T) {
	t.Parallel()

	sendCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			if r.URL.Query().Get("channelId") == "c_123" {
				http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
				return
			}
			t.Fatalf("unexpected getChannel query: %s", r.URL.RawQuery)
		case "/sendMessage":
			sendCalls++
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_999"}`))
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
	if err := store.SaveAliases(context.Background(), alias.Catalog{
		Entries: []alias.Entry{
			{
				Alias:                "bot",
				Kind:                 alias.KindChannel,
				CanonicalChannelID:   "c_123",
				CanonicalChannelName: "bot",
				DisplayName:          "#bot",
			},
		},
	}); err != nil {
		t.Fatalf("SaveAliases() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-channel",
		"--target", "bot",
		"--text", "deploy complete",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want failure; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if sendCalls != 0 {
		t.Fatalf("sendMessage calls = %d, want 0 after exact alias target lookup failure", sendCalls)
	}
}
