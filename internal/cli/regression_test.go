package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/alias"
	"github.com/ignat/pumble-cli/internal/core/auth"
)

func TestJSONIntentIgnoresLiteralFlagLikeTextOperand(t *testing.T) {
	t.Parallel()

	configDir := writeSavedProfile(t)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-dm",
		"--email", "ann@example.com",
		"--text", "--json",
		"--preview=false",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want non-zero without JSON envelope", exitCode)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty when --json is only a literal operand", stdout.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("stderr empty, want plain error output")
	}
}

func TestAPIKeyIntentIgnoresLiteralFlagLikeTextOperand(t *testing.T) {
	t.Parallel()

	configDir := writeSavedProfile(t)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-dm",
		"--email", "ann@example.com",
		"--text", "--api-key",
		"--preview",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}

	var envelope struct {
		Mode             string  `json:"mode"`
		CredentialSource *string `json:"credentialSource"`
		Data             struct {
			Text string `json:"text"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Mode != "preview" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "preview")
	}
	if envelope.CredentialSource == nil || *envelope.CredentialSource != "saved" {
		t.Fatalf("credentialSource = %#v, want saved", envelope.CredentialSource)
	}
	if envelope.Data.Text != "--api-key" {
		t.Fatalf("text = %q, want literal operand preserved", envelope.Data.Text)
	}
}

func TestConversationListRejectsExplicitEmptyKind(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"conversation", "list", "--kind=", "--json"}, IOStreams{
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
		Error struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "config" {
		t.Fatalf("error = %#v, want cli_invalid/config", envelope.Error)
	}
}

func TestFileUploadExplicitUserIDFailsOnLocalFileBeforeAddonAuth(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"file", "upload",
		"--user-id", "user_owner",
		"--file", "/definitely/missing.pdf",
		"--text", "hello",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 6 {
		t.Fatalf("Execute() exitCode = %d, want 6 for local_fs failure", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Error struct {
			Stage   string         `json:"stage"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Error.Stage != "local_fs" {
		t.Fatalf("error.stage = %q, want %q to prove auth was not required first", envelope.Error.Stage, "local_fs")
	}
	if got := envelope.Error.Details["uploadStage"]; got != "validate_local" {
		t.Fatalf("error.details.uploadStage = %#v, want %q", got, "validate_local")
	}
}

func TestFileUploadTargetUserIDFailsOnLocalFileBeforeAddonAuth(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"file", "upload",
		"--target", "u_123",
		"--file", "/definitely/missing.pdf",
		"--text", "hello",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 6 {
		t.Fatalf("Execute() exitCode = %d, want 6 for local_fs failure", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Error struct {
			Stage   string         `json:"stage"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Error.Stage != "local_fs" {
		t.Fatalf("error.stage = %q, want %q to prove auth was not required first", envelope.Error.Stage, "local_fs")
	}
	if got := envelope.Error.Details["uploadStage"]; got != "validate_local" {
		t.Fatalf("error.details.uploadStage = %#v, want %q", got, "validate_local")
	}
}

func TestFileUploadTargetEmailResolvesBeforeSessionFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			_, _ = w.Write([]byte(`[{"id":"u_123","email":"ann@example.com","name":"Ann Morrison","workspaceId":"ws_123"}]`))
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

	filePath := filepath.Join(t.TempDir(), "design.pdf")
	if err := os.WriteFile(filePath, []byte("pdf"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"file", "upload",
		"--target", "ann@example.com",
		"--file", filePath,
		"--text", "hello",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 3 {
		t.Fatalf("Execute() exitCode = %d, want 3 for session-backed auth failure after target lookup", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		CredentialSource *string `json:"credentialSource"`
		SessionSource    any     `json:"sessionSource"`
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
	if envelope.Error.Stage != "auth" {
		t.Fatalf("error.stage = %q, want auth after visible-user lookup succeeds and session resolution fails", envelope.Error.Stage)
	}
	if envelope.SessionSource != nil {
		t.Fatalf("sessionSource = %#v, want nil when no local session was resolved", envelope.SessionSource)
	}
}

func TestFileUploadTargetEmailAliasResolvesBeforeSessionFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			_, _ = w.Write([]byte(`[{"id":"u_123","email":"ann@example.com","name":"Ann Morrison","workspaceId":"ws_123"}]`))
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

	filePath := filepath.Join(t.TempDir(), "design.pdf")
	if err := os.WriteFile(filePath, []byte("pdf"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"file", "upload",
		"--target", "ann",
		"--file", filePath,
		"--text", "hello",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 3 {
		t.Fatalf("Execute() exitCode = %d, want 3 for session-backed auth failure after alias-backed lookup", exitCode)
	}

	var envelope struct {
		CredentialSource *string `json:"credentialSource"`
		SessionSource    any     `json:"sessionSource"`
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
	if envelope.Error.Stage != "auth" {
		t.Fatalf("error.stage = %q, want auth after alias-backed visible-user lookup succeeds and session resolution fails", envelope.Error.Stage)
	}
	if envelope.SessionSource != nil {
		t.Fatalf("sessionSource = %#v, want nil when no local session was resolved", envelope.SessionSource)
	}
}

func TestFileUploadTargetFallsThroughToVisibleUserLookupAfterAliasMiss(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			_, _ = w.Write([]byte(`[{"id":"u_123","email":"ann@example.com","name":"Ann Morrison","workspaceId":"ws_123"}]`))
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

	filePath := filepath.Join(t.TempDir(), "design.pdf")
	if err := os.WriteFile(filePath, []byte("pdf"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"file", "upload",
		"--target", "ann@example.com",
		"--file", filePath,
		"--text", "hello",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 3 {
		t.Fatalf("Execute() exitCode = %d, want 3 for missing local session after visible-user lookup", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		CredentialSource *string `json:"credentialSource"`
		SessionSource    any     `json:"sessionSource"`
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
	if envelope.Error.Stage != "auth" {
		t.Fatalf("error.stage = %q, want auth after user lookup succeeds and session resolution fails", envelope.Error.Stage)
	}
	if envelope.SessionSource != nil {
		t.Fatalf("sessionSource = %#v, want nil when no local session was resolved", envelope.SessionSource)
	}
}

func TestFileDownloadJSONFailurePreservesSessionSourceEnvelopeField(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getChannel":
			_, _ = w.Write([]byte(`{"channel":{"id":"c_123","name":"bot","channelType":"PUBLIC"}}`))
		case "/fetchMessage":
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123","files":[{"id":"f_123","name":"design.pdf","path":"https://files.pumble.com/file.pdf"}]}`))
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
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"file", "download",
		"--channel-name", "bot",
		"--message-id", "m_123",
		"--file-id", "f_123",
		"--output", filepath.Join(t.TempDir(), "missing", "design.pdf"),
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 6 {
		t.Fatalf("Execute() exitCode = %d, want 6 for local filesystem failure", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		CredentialSource *string `json:"credentialSource"`
		SessionSource    any     `json:"sessionSource"`
		Error            struct {
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.CredentialSource != nil {
		t.Fatalf("credentialSource = %#v, want nil when local output validation fails before credential resolution", envelope.CredentialSource)
	}
	if envelope.Error.Stage != "local_fs" {
		t.Fatalf("error.stage = %q, want local_fs when output validation fails before session-backed transfer", envelope.Error.Stage)
	}
	if envelope.SessionSource != nil {
		t.Fatalf("sessionSource = %#v, want explicit null field on pre-transfer local_fs failures", envelope.SessionSource)
	}
}

func TestDeriveDirectMessageGroupActorPreservesInferredCallerIDWhenListUsersOmitsVisibleRow(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listChannels":
			_, _ = w.Write([]byte(`[
				{"channel":{"id":"dm_1","name":"","channelType":"DIRECT","isArchived":false},"users":["u_self","u_ann"]},
				{"channel":{"id":"dm_2","name":"","channelType":"DIRECT","isArchived":false},"users":["u_self","u_carol"]}
			]`))
		case "/listUsers":
			_, _ = w.Write([]byte(`[
				{"id":"u_ann","email":"ann@example.com","name":"Ann Morrison"},
				{"id":"u_carol","email":"carol@example.com","name":"Carol Jones"}
			]`))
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

	client, _, err := newAddonClient(&CommandContext{
		Context: context.Background(),
		Streams: IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
		Options: &GlobalOptions{ConfigDir: configDir},
	})
	if err != nil {
		t.Fatalf("newAddonClient() error = %v", err)
	}

	actor, err := deriveDirectMessageGroupActor(context.Background(), client, []string{"ann@example.com", "carol@example.com"}, nil)
	if err != nil {
		t.Fatalf("deriveDirectMessageGroupActor() error = %v", err)
	}
	if actor.UserID != "u_self" {
		t.Fatalf("actor.UserID = %q, want inferred caller ID preserved", actor.UserID)
	}
}

func TestDeriveDirectMessageGroupActorReturnsEmptyWhenCallerCannotBeDerived(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listChannels":
			_, _ = w.Write([]byte(`[
				{"channel":{"id":"dm_1","name":"","channelType":"DIRECT","isArchived":false},"users":["u_ann","u_bob"]},
				{"channel":{"id":"dm_2","name":"","channelType":"DIRECT","isArchived":false},"users":["u_carol","u_dan"]}
			]`))
		case "/listUsers":
			_, _ = w.Write([]byte(`[
				{"id":"u_ann","email":"ann@example.com","name":"Ann Morrison"},
				{"id":"u_carol","email":"carol@example.com","name":"Carol Jones"}
			]`))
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

	client, _, err := newAddonClient(&CommandContext{
		Context: context.Background(),
		Streams: IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
		Options: &GlobalOptions{ConfigDir: configDir},
	})
	if err != nil {
		t.Fatalf("newAddonClient() error = %v", err)
	}

	actor, err := deriveDirectMessageGroupActor(context.Background(), client, []string{"ann@example.com", "carol@example.com"}, nil)
	if err != nil {
		t.Fatalf("deriveDirectMessageGroupActor() error = %v", err)
	}
	if actor.UserID != "" || actor.Email != "" || actor.DisplayName != "" {
		t.Fatalf("actor = %#v, want empty actor when caller cannot be derived", actor)
	}
}

func TestDeriveDirectMessageGroupActorInfersCallerFromSingleMatchedDirectMessage(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listChannels":
			_, _ = w.Write([]byte(`[
				{"channel":{"id":"dm_1","name":"","channelType":"DIRECT","isArchived":false},"users":["u_self","u_ann"]}
			]`))
		case "/listUsers":
			_, _ = w.Write([]byte(`[
				{"id":"u_ann","email":"ann@example.com","name":"Ann Morrison"},
				{"id":"u_bob","email":"bob@example.com","name":"Bob Carter"}
			]`))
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

	client, _, err := newAddonClient(&CommandContext{
		Context: context.Background(),
		Streams: IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
		Options: &GlobalOptions{ConfigDir: configDir},
	})
	if err != nil {
		t.Fatalf("newAddonClient() error = %v", err)
	}

	actor, err := deriveDirectMessageGroupActor(context.Background(), client, []string{"ann@example.com", "bob@example.com"}, nil)
	if err != nil {
		t.Fatalf("deriveDirectMessageGroupActor() error = %v", err)
	}
	if actor.UserID != "u_self" {
		t.Fatalf("actor.UserID = %q, want inferred caller from single visible DM", actor.UserID)
	}
}

func TestMessageSendDMAliasTrustFailureIsSurfacedBeforeAddonAuth(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.Symlink(filepath.Join(configDir, "missing-aliases.json"), filepath.Join(configDir, "aliases.json")); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-dm",
		"--target", "ann",
		"--text", "hi",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want non-zero alias trust failure", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Error   struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message send-dm")
	}
	if envelope.Error.Code != "credential_storage_invalid" || envelope.Error.Stage != "config" {
		t.Fatalf("error = %#v, want credential_storage_invalid/config", envelope.Error)
	}
}

func TestMessageSendChannelAliasTrustFailureIsSurfacedBeforeAddonAuth(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.Symlink(filepath.Join(configDir, "missing-aliases.json"), filepath.Join(configDir, "aliases.json")); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-channel",
		"--target", "bot",
		"--text", "hi",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want non-zero alias trust failure", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Error   struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-channel" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message send-channel")
	}
	if envelope.Error.Code != "credential_storage_invalid" || envelope.Error.Stage != "config" {
		t.Fatalf("error = %#v, want credential_storage_invalid/config", envelope.Error)
	}
}

func TestMessageSendDMRejectsCanonicalWrongKindTargetBeforeCredentialLookup(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"message", "send-dm",
		"--target", "c_123",
		"--text", "hi",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Error   struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message send-dm")
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "resolution" {
		t.Fatalf("error = %#v, want cli_invalid/resolution", envelope.Error)
	}
}

func TestMessageSendChannelRejectsCanonicalWrongKindTargetBeforeCredentialLookup(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"message", "send-channel",
		"--target", "u_123",
		"--text", "hi",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Error   struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-channel" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message send-channel")
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "resolution" {
		t.Fatalf("error = %#v, want cli_invalid/resolution", envelope.Error)
	}
}

func writeSavedProfile(t *testing.T) string {
	t.Helper()

	configDir := t.TempDir()
	store := configstore.NewStore(configDir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		APIBaseURL:  "https://example.invalid",
		SavedAPIKey: "saved-key",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}
	return configDir
}
