package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/cli"
	"github.com/ignat/pumble-cli/internal/core/alias"
	"github.com/ignat/pumble-cli/internal/core/auth"
	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
)

func TestAddonClientDiscoveryEndpointsFollowDocumentedContract(t *testing.T) {
	t.Parallel()

	var searchBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("ApiKey"); got != "test-key" {
			t.Fatalf("ApiKey header = %q, want %q", got, "test-key")
		}

		switch r.URL.Path {
		case "/listUsers":
			writeJSON(t, w, loadFixture(t, "list_users.json"))
		case "/listChannels":
			writeJSON(t, w, loadFixture(t, "list_channels.json"))
		case "/getChannel":
			if got := r.URL.Query().Get("channel"); got != "bot" {
				t.Fatalf("getChannel channel query = %q, want %q", got, "bot")
			}
			writeJSON(t, w, loadFixture(t, "get_channel.json"))
		case "/listMessages":
			if got := r.URL.Query().Get("channel"); got != "bot" {
				t.Fatalf("listMessages channel query = %q, want %q", got, "bot")
			}
			if got := r.URL.Query().Get("limit"); got != "20" {
				t.Fatalf("listMessages limit = %q, want %q", got, "20")
			}
			writeJSON(t, w, loadFixture(t, "list_messages.json"))
		case "/searchMessages":
			if err := json.NewDecoder(r.Body).Decode(&searchBody); err != nil {
				t.Fatalf("Decode(search body) error = %v", err)
			}
			writeJSON(t, w, loadFixture(t, "search_messages.json"))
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

	users, err := client.ListUsers(context.Background())
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("ListUsers() users = %d, want 2", len(users))
	}

	conversations, err := client.ListConversations(context.Background())
	if err != nil {
		t.Fatalf("ListConversations() error = %v", err)
	}
	if len(conversations) != 2 {
		t.Fatalf("ListConversations() conversations = %d, want 2", len(conversations))
	}
	if conversations[1].Kind != "dm" {
		t.Fatalf("ListConversations() second kind = %q, want %q", conversations[1].Kind, "dm")
	}
	if len(conversations[1].Participants) != 2 {
		t.Fatalf("ListConversations() DM participants = %d, want 2", len(conversations[1].Participants))
	}
	if conversations[1].ChannelID != "" || conversations[1].ChannelName != "" {
		t.Fatalf("ListConversations() DM channel-only fields = %#v, want empty channelId/channelName", conversations[1])
	}
	if conversations[1].ConversationID == "" {
		t.Fatalf("ListConversations() DM conversationId = %q, want canonical conversation ID", conversations[1].ConversationID)
	}
	if conversations[1].Participants[0].DisplayName != "Ann Morrison" || conversations[1].Participants[0].Email != "ann@example.com" {
		t.Fatalf("ListConversations() first DM participant = %#v, want visible display metadata", conversations[1].Participants[0])
	}
	if !strings.Contains(conversations[1].DisplayLabel, "Ann Morrison <ann@example.com>") {
		t.Fatalf("ListConversations() displayLabel = %q, want participant display metadata", conversations[1].DisplayLabel)
	}

	channel, err := client.GetChannel(context.Background(), "", "bot")
	if err != nil {
		t.Fatalf("GetChannel() error = %v", err)
	}
	if channel.ChannelID != "c_123" {
		t.Fatalf("GetChannel() channelID = %q, want %q", channel.ChannelID, "c_123")
	}

	messages, err := client.ListChannelMessages(context.Background(), messaging.ChannelSelector{ChannelName: "bot"}, 20)
	if err != nil {
		t.Fatalf("ListChannelMessages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].ID != "m_123" {
		t.Fatalf("ListChannelMessages() = %#v, want m_123", messages)
	}

	searchResults, err := client.SearchChannelMessages(context.Background(), messaging.ChannelSelector{ChannelName: "bot"}, "deploy")
	if err != nil {
		t.Fatalf("SearchChannelMessages() error = %v", err)
	}
	if len(searchResults) != 1 || searchResults[0].ID != "m_456" {
		t.Fatalf("SearchChannelMessages() = %#v, want m_456", searchResults)
	}
	if got := searchBody["text"]; got != "deploy" {
		t.Fatalf("search body text = %#v, want %q", got, "deploy")
	}
	inValues, ok := searchBody["in"].([]any)
	if !ok || len(inValues) != 1 || inValues[0] != "bot" {
		t.Fatalf("search body in = %#v, want [bot]", searchBody["in"])
	}
}

func TestCLIHistoryJSONPreservesExplicitMessageAndFileReferences(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			writeJSON(t, w, loadFixture(t, "get_channel.json"))
		case "/listUsers":
			writeJSON(t, w, loadFixture(t, "list_users.json"))
		case "/listMessages":
			writeJSON(t, w, loadFixture(t, "list_messages.json"))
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
		"message", "history",
		"--channel-name", "bot",
		"--limit", "20",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}

	var envelope struct {
		OK               bool    `json:"ok"`
		Command          string  `json:"command"`
		CredentialSource *string `json:"credentialSource"`
		Data             struct {
			Channel struct {
				ChannelID   string `json:"channelId"`
				ChannelName string `json:"channelName"`
			} `json:"channel"`
			Messages []struct {
				Ref struct {
					MessageID   string `json:"messageId"`
					ChannelID   string `json:"channelId"`
					ChannelName string `json:"channelName"`
				} `json:"ref"`
				Reactions []struct {
					Emoji string `json:"emoji"`
				} `json:"reactions"`
				Files []struct {
					FileID       string `json:"fileId"`
					Name         string `json:"name"`
					LocatorState string `json:"locatorState"`
				} `json:"files"`
			} `json:"messages"`
			VisibilityScope string `json:"visibilityScope"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if !envelope.OK {
		t.Fatalf("ok = false, want true; stdout=%q", stdout.String())
	}
	if envelope.Command != "message history" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message history")
	}
	if envelope.CredentialSource == nil || *envelope.CredentialSource != "saved" {
		t.Fatalf("credentialSource = %#v, want saved", envelope.CredentialSource)
	}
	if envelope.Data.Channel.ChannelID != "c_123" || envelope.Data.Channel.ChannelName != "bot" {
		t.Fatalf("channel = %#v, want c_123/bot", envelope.Data.Channel)
	}
	if len(envelope.Data.Messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(envelope.Data.Messages))
	}
	message := envelope.Data.Messages[0]
	if message.Ref.MessageID != "m_123" || message.Ref.ChannelID != "c_123" || message.Ref.ChannelName != "bot" {
		t.Fatalf("message.ref = %#v, want explicit message reference", message.Ref)
	}
	if len(message.Reactions) != 1 || message.Reactions[0].Emoji != "thumbsup" {
		t.Fatalf("message.reactions = %#v, want thumbsup", message.Reactions)
	}
	if len(message.Files) != 2 {
		t.Fatalf("message.files = %d, want 2 visible file refs", len(message.Files))
	}
	if message.Files[0].LocatorState != "present" || message.Files[1].LocatorState != "missing" {
		t.Fatalf("message.files = %#v, want present+missing locator states", message.Files)
	}
	if !strings.Contains(envelope.Data.VisibilityScope, "visible") {
		t.Fatalf("visibilityScope = %q, want visible-scoped label", envelope.Data.VisibilityScope)
	}
}

func TestCLIUserLookupAliasResolutionRefreshesSelectedVisibleUser(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			writeJSON(t, w, loadFixture(t, "list_users.json"))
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
		Entries: []alias.Entry{{
			Alias:           "ann",
			NormalizedAlias: "ann",
			Kind:            alias.KindUser,
			CanonicalEmail:  "ann@example.com",
			DisplayName:     "Ann Morrison",
		}},
	}); err != nil {
		t.Fatalf("SaveAliases() error = %v", err)
	}

	var stdout bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"--config-dir", configDir,
		"user", "lookup",
		"--query", "ann",
		"--json",
	}, cli.IOStreams{Out: &stdout, ErrOut: &bytes.Buffer{}})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d; stdout=%q", exitCode, stdout.String())
	}

	var envelope struct {
		Data struct {
			Status     string `json:"status"`
			Resolution struct {
				Status   string `json:"status"`
				Selected struct {
					Kind   string `json:"kind"`
					UserID string `json:"userId"`
					Email  string `json:"email"`
				} `json:"selected"`
			} `json:"resolution"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Data.Status != "resolved" || envelope.Data.Resolution.Status != "resolved" {
		t.Fatalf("status/resolution = %q/%q, want resolved/resolved", envelope.Data.Status, envelope.Data.Resolution.Status)
	}
	if envelope.Data.Resolution.Selected.Kind != "user" || envelope.Data.Resolution.Selected.UserID == "" {
		t.Fatalf("resolution.selected = %#v, want resolved canonical user target", envelope.Data.Resolution.Selected)
	}
}

func TestCLIConversationLookupAliasResolutionRefreshesResolvedConversation(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			writeJSON(t, w, loadFixture(t, "list_users.json"))
		case "/listChannels":
			writeJSON(t, w, loadFixture(t, "list_channels.json"))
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
		Entries: []alias.Entry{{
			Alias:           "ann",
			NormalizedAlias: "ann",
			Kind:            alias.KindUser,
			CanonicalEmail:  "ann@example.com",
			DisplayName:     "Ann Morrison",
		}},
	}); err != nil {
		t.Fatalf("SaveAliases() error = %v", err)
	}

	var stdout bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"--config-dir", configDir,
		"conversation", "lookup",
		"--query", "ann",
		"--json",
	}, cli.IOStreams{Out: &stdout, ErrOut: &bytes.Buffer{}})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d; stdout=%q", exitCode, stdout.String())
	}

	var envelope struct {
		Data struct {
			Status     string `json:"status"`
			Resolution struct {
				Status   string `json:"status"`
				Selected struct {
					Kind           string `json:"kind"`
					ConversationID string `json:"conversationId"`
				} `json:"selected"`
			} `json:"resolution"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Data.Status != "resolved" || envelope.Data.Resolution.Status != "resolved" {
		t.Fatalf("status/resolution = %q/%q, want resolved/resolved", envelope.Data.Status, envelope.Data.Resolution.Status)
	}
	if envelope.Data.Resolution.Selected.Kind != "dm" || envelope.Data.Resolution.Selected.ConversationID == "" {
		t.Fatalf("resolution.selected = %#v, want resolved DM conversation target", envelope.Data.Resolution.Selected)
	}
}

func TestCLIMessageHistoryUsesOneCanonicalResolvedSelectorDownstream(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			if got := r.URL.Query().Get("channel"); got != "bot" {
				t.Fatalf("getChannel channel query = %q, want %q", got, "bot")
			}
			writeJSON(t, w, loadFixture(t, "get_channel.json"))
		case "/listUsers":
			writeJSON(t, w, loadFixture(t, "list_users.json"))
		case "/listMessages":
			if got := r.URL.Query().Get("channelId"); got != "c_123" {
				t.Fatalf("listMessages channelId query = %q, want %q", got, "c_123")
			}
			if got := r.URL.Query().Get("channel"); got != "" {
				t.Fatalf("listMessages channel query = %q, want empty after canonical resolution", got)
			}
			writeJSON(t, w, loadFixture(t, "list_messages.json"))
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
		"message", "history",
		"--channel-name", "bot",
		"--limit", "20",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stderr=%q; stdout=%q", exitCode, stderr.String(), stdout.String())
	}
}

func TestCLIMessageSearchUsesOneCanonicalResolvedSelectorDownstream(t *testing.T) {
	t.Parallel()

	var searchBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			if got := r.URL.Query().Get("channel"); got != "bot" {
				t.Fatalf("getChannel channel query = %q, want %q", got, "bot")
			}
			writeJSON(t, w, loadFixture(t, "get_channel.json"))
		case "/listUsers":
			writeJSON(t, w, loadFixture(t, "list_users.json"))
		case "/searchMessages":
			if err := json.NewDecoder(r.Body).Decode(&searchBody); err != nil {
				t.Fatalf("Decode(search body) error = %v", err)
			}
			writeJSON(t, w, loadFixture(t, "search_messages.json"))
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
		"message", "search",
		"--channel-name", "bot",
		"--query", "deploy",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stderr=%q; stdout=%q", exitCode, stderr.String(), stdout.String())
	}

	inValues, ok := searchBody["in"].([]any)
	if !ok || len(inValues) != 1 || inValues[0] != "c_123" {
		t.Fatalf("search body in = %#v, want single canonical resolved selector [c_123]", searchBody["in"])
	}
}

func TestCLIMessageHistoryFailurePreservesCredentialSource(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			writeJSON(t, w, loadFixture(t, "get_channel.json"))
		case "/listMessages":
			http.Error(w, `{"message":"boom"}`, http.StatusBadGateway)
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
		"message", "history",
		"--channel-name", "bot",
		"--limit", "20",
		"--json",
	}, cli.IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want non-zero failure", exitCode)
	}

	var envelope struct {
		CredentialSource *string `json:"credentialSource"`
		Error            struct {
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.CredentialSource == nil || *envelope.CredentialSource != "saved" {
		t.Fatalf("credentialSource = %#v, want saved", envelope.CredentialSource)
	}
	if envelope.Error.Stage == "" {
		t.Fatalf("error.stage empty, want populated failure envelope")
	}
}

func TestCLIMessageSearchFailurePreservesCredentialSource(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			writeJSON(t, w, loadFixture(t, "get_channel.json"))
		case "/searchMessages":
			http.Error(w, `{"message":"boom"}`, http.StatusBadGateway)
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
		"message", "search",
		"--channel-name", "bot",
		"--query", "deploy",
		"--json",
	}, cli.IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want non-zero failure", exitCode)
	}

	var envelope struct {
		CredentialSource *string `json:"credentialSource"`
		Error            struct {
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.CredentialSource == nil || *envelope.CredentialSource != "saved" {
		t.Fatalf("credentialSource = %#v, want saved", envelope.CredentialSource)
	}
	if envelope.Error.Stage == "" {
		t.Fatalf("error.stage empty, want populated failure envelope")
	}
}

func TestCLIConversationListRejectsInvalidKindLocally(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"conversation", "list",
		"--kind", "dms",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2 for local CLI/config failure", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.OK {
		t.Fatalf("ok = true, want false; stdout=%q", stdout.String())
	}
	if envelope.Error.Code != "cli_invalid" {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, "cli_invalid")
	}
}

func TestListConversationsFallsBackWhenUserEnrichmentIsUnavailable(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			http.Error(w, `{"error":"unavailable"}`, http.StatusForbidden)
		case "/listChannels":
			writeJSON(t, w, loadFixture(t, "list_channels.json"))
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

	conversations, err := client.ListConversations(context.Background())
	if err != nil {
		t.Fatalf("ListConversations() error = %v", err)
	}
	if len(conversations) != 2 {
		t.Fatalf("ListConversations() conversations = %d, want 2 visible conversations", len(conversations))
	}
	if conversations[0].Kind != discovery.ConversationKindChannel {
		t.Fatalf("ListConversations() first kind = %q, want %q", conversations[0].Kind, discovery.ConversationKindChannel)
	}
	if conversations[1].Kind != discovery.ConversationKindDM {
		t.Fatalf("ListConversations() second kind = %q, want %q", conversations[1].Kind, discovery.ConversationKindDM)
	}
	if len(conversations[1].Participants) != 2 {
		t.Fatalf("ListConversations() DM participants = %d, want 2 entries with fallback IDs", len(conversations[1].Participants))
	}
}

func TestListChannelMessagesTrimsSelectorBeforeForwarding(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/listMessages" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("channel"); got != "bot" {
			t.Fatalf("channel query = %q, want trimmed %q", got, "bot")
		}
		writeJSON(t, w, loadFixture(t, "list_messages.json"))
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	messages, err := client.ListChannelMessages(context.Background(), messaging.ChannelSelector{ChannelName: "  bot  "}, 20)
	if err != nil {
		t.Fatalf("ListChannelMessages() error = %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("ListChannelMessages() messages = %d, want 1", len(messages))
	}
}

func TestListChannelMessagesAcceptsDocumentedEnvelopeShape(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/listMessages" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		writeJSON(t, w, loadFixture(t, "list_messages.json"))
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	messages, err := client.ListChannelMessages(context.Background(), messaging.ChannelSelector{ChannelName: "bot"}, 20)
	if err != nil {
		t.Fatalf("ListChannelMessages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].ID != "m_123" {
		t.Fatalf("ListChannelMessages() = %#v, want m_123 from envelope payload", messages)
	}
}

func TestListChannelMessagesAcceptsLegacyBareArrayShape(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/listMessages" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		writeJSON(t, w, []byte(`[
			{
				"id": "m_legacy",
				"workspaceId": "w_1",
				"channelId": "c_123",
				"author": "u_1",
				"text": "legacy payload"
			}
		]`))
	}))
	defer server.Close()

	client := addonapi.NewClient(addonapi.Options{
		BaseURL: server.URL,
		Credential: auth.ActiveCredentials{
			APIKey: "test-key",
			Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
		},
	})

	messages, err := client.ListChannelMessages(context.Background(), messaging.ChannelSelector{ChannelName: "bot"}, 20)
	if err != nil {
		t.Fatalf("ListChannelMessages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].ID != "m_legacy" {
		t.Fatalf("ListChannelMessages() = %#v, want m_legacy from legacy bare-array payload", messages)
	}
}

func TestCLIMessageHistoryRejectsSelectorErrorsBeforeAuthLoading(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"message", "history",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.OK {
		t.Fatalf("ok = true, want false; stdout=%q", stdout.String())
	}
	if envelope.Error.Code != string(coreerrors.CodeCLIInvalid) {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, coreerrors.CodeCLIInvalid)
	}
	if strings.Contains(stdout.String(), "credential_missing") {
		t.Fatalf("stdout = %q, want selector/config error before credential loading", stdout.String())
	}
}

func TestCLIMessageSearchRejectsMixedSelectorsBeforeAuthLoading(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"message", "search",
		"--channel-id", "c_123",
		"--channel-name", "bot",
		"--query", "deploy",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.OK {
		t.Fatalf("ok = true, want false; stdout=%q", stdout.String())
	}
	if envelope.Error.Code != string(coreerrors.CodeCLIInvalid) {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, coreerrors.CodeCLIInvalid)
	}
	if strings.Contains(stdout.String(), "credential_missing") {
		t.Fatalf("stdout = %q, want selector/config error before credential loading", stdout.String())
	}
}

func TestCLIMessageSearchRejectsEmptyQueryBeforeAuthLoading(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"message", "search",
		"--channel-name", "bot",
		"--query", "   ",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.OK {
		t.Fatalf("ok = true, want false; stdout=%q", stdout.String())
	}
	if envelope.Error.Code != string(coreerrors.CodeCLIInvalid) {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, coreerrors.CodeCLIInvalid)
	}
	if strings.Contains(stdout.String(), "credential_missing") {
		t.Fatalf("stdout = %q, want local invalid-input error before credential loading", stdout.String())
	}
}

func TestCLIMessageHistoryRejectsNonPositiveLimitBeforeAuthLoading(t *testing.T) {
	t.Parallel()

	for _, limit := range []string{"0", "-1"} {
		t.Run(limit, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			exitCode := cli.Execute(context.Background(), []string{
				"message", "history",
				"--channel-name", "bot",
				"--limit", limit,
				"--json",
			}, cli.IOStreams{
				Out:    &stdout,
				ErrOut: &stderr,
			})
			if exitCode != 2 {
				t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
			}
			if stderr.Len() != 0 {
				t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
			}

			var envelope struct {
				OK    bool `json:"ok"`
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
				t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
			}
			if envelope.OK {
				t.Fatalf("ok = true, want false; stdout=%q", stdout.String())
			}
			if envelope.Error.Code != string(coreerrors.CodeCLIInvalid) {
				t.Fatalf("error.code = %q, want %q", envelope.Error.Code, coreerrors.CodeCLIInvalid)
			}
			if strings.Contains(stdout.String(), "credential_missing") {
				t.Fatalf("stdout = %q, want local invalid-input error before credential loading", stdout.String())
			}
		})
	}
}

func TestCLIUserLookupRejectsEmptyQueryBeforeAuthLoading(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"user", "lookup",
		"--query", "   ",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.OK {
		t.Fatalf("ok = true, want false; stdout=%q", stdout.String())
	}
	if envelope.Error.Code != string(coreerrors.CodeCLIInvalid) {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, coreerrors.CodeCLIInvalid)
	}
	if strings.Contains(stdout.String(), "credential_missing") {
		t.Fatalf("stdout = %q, want local invalid-input error before credential loading", stdout.String())
	}
}

func TestCLIConversationLookupRejectsEmptyQueryBeforeAuthLoading(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{
		"conversation", "lookup",
		"--query", "   ",
		"--json",
	}, cli.IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.OK {
		t.Fatalf("ok = true, want false; stdout=%q", stdout.String())
	}
	if envelope.Error.Code != string(coreerrors.CodeCLIInvalid) {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, coreerrors.CodeCLIInvalid)
	}
	if strings.Contains(stdout.String(), "credential_missing") {
		t.Fatalf("stdout = %q, want local invalid-input error before credential loading", stdout.String())
	}
}

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("..", "fixtures", "addonapi", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	return data
}

func writeJSON(t *testing.T, w http.ResponseWriter, body []byte) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	_, err := w.Write(body)
	if err != nil {
		t.Fatalf("ResponseWriter.Write() error = %v", err)
	}
}
