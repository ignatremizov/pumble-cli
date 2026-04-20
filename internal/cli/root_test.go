package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/auth"
	"github.com/ignat/pumble-cli/internal/core/files"
)

type stubConfigInitSessionStore struct {
	source files.SessionSource
	err    error
}

func (store stubConfigInitSessionStore) Resolve(context.Context) (files.SessionSource, error) {
	return store.source, store.err
}

type stubConfigInitMultiSessionStore struct {
	sources []files.SessionSource
	err     error
}

func (store stubConfigInitMultiSessionStore) ResolveAll(context.Context) ([]files.SessionSource, error) {
	return store.sources, store.err
}

func TestRootJSONReturnsSharedEnvelope(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["ok"] != true {
		t.Fatalf("ok = %v, want true", envelope["ok"])
	}
	if envelope["command"] != "pumble" {
		t.Fatalf("command = %v, want %q", envelope["command"], "pumble")
	}
	if _, ok := envelope["credentialSource"]; !ok {
		t.Fatal("credentialSource missing, want explicit null")
	}
	if envelope["credentialSource"] != nil {
		t.Fatalf("credentialSource = %v, want nil", envelope["credentialSource"])
	}
	dataValue, ok := envelope["data"].(map[string]any)
	if !ok {
		t.Fatalf("data = %T, want object", envelope["data"])
	}
	if dataValue["message"] != "Select a concrete subcommand." {
		t.Fatalf("data.message = %v, want %q", dataValue["message"], "Select a concrete subcommand.")
	}
	subcommands, ok := dataValue["availableSubcommands"].([]any)
	if !ok {
		t.Fatalf("availableSubcommands = %T, want array", dataValue["availableSubcommands"])
	}
	for _, item := range subcommands {
		if item == "completion" {
			t.Fatal("availableSubcommands unexpectedly contains completion")
		}
	}
	foundHelp := false
	helpCount := 0
	for _, item := range subcommands {
		if item == "help" {
			foundHelp = true
			helpCount++
		}
	}
	if !foundHelp {
		t.Fatal("availableSubcommands missing help")
	}
	if helpCount != 1 {
		t.Fatalf("availableSubcommands contains help %d times, want 1", helpCount)
	}
}

func TestNamespaceJSONReturnsSharedEnvelope(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"user", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command          string         `json:"command"`
		CredentialSource any            `json:"credentialSource"`
		Data             map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "user" {
		t.Fatalf("command = %q, want %q", envelope.Command, "user")
	}
	if envelope.CredentialSource != nil {
		t.Fatalf("credentialSource = %v, want nil", envelope.CredentialSource)
	}
	if envelope.Data["status"] != "placeholder" {
		t.Fatalf("data.status = %v, want %q", envelope.Data["status"], "placeholder")
	}
	if envelope.Data["message"] != "Select a concrete subcommand." {
		t.Fatalf("data.message = %v, want %q", envelope.Data["message"], "Select a concrete subcommand.")
	}
}

func TestHelpJSONForImplementedLeafReturnsHelpEnvelope(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "message", "send-dm", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help message send-dm")
	}
	if envelope.Data["topic"] != "help message send-dm" {
		t.Fatalf("data.topic = %v, want %q", envelope.Data["topic"], "help message send-dm")
	}
	if envelope.Data["usage"] == nil {
		t.Fatal("data.usage missing, want concrete help payload")
	}
	if _, ok := envelope.Data["status"]; ok {
		t.Fatalf("data.status = %v, want no placeholder status", envelope.Data["status"])
	}
}

func TestLeafHelpFlagWithLeafFlagsReturnsHelpEnvelope(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "send-dm", "--help", "--email", "ann@example.com", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help message send-dm")
	}
}

func TestAliasAddHelpJSONUsesExplicitSelectorGrammar(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "alias", "add", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help alias add" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help alias add")
	}
	wantUsage := "pumble alias add --alias <value> --kind <user|channel> ((--user-id <id> | --email <email>) | (--channel-id <id> | --channel-name <name>)) [--display-name <text>]"
	if envelope.Data["usage"] != wantUsage {
		t.Fatalf("data.usage = %v, want %q", envelope.Data["usage"], wantUsage)
	}
}

func TestAliasUpdateHelpJSONUsesExplicitSelectorGrammar(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "alias", "update", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help alias update" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help alias update")
	}
	wantUsage := "pumble alias update --alias <value> [--new-alias <value>] [--kind <user|channel>] [((--user-id <id> | --email <email>) | (--channel-id <id> | --channel-name <name>))] [--display-name <text>]"
	if envelope.Data["usage"] != wantUsage {
		t.Fatalf("data.usage = %v, want %q", envelope.Data["usage"], wantUsage)
	}
}

func TestRootHelpFlagConsumesUnknownPreTopicFlagValue(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--help", "--email", "ann@example.com", "message", "send-dm", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help message send-dm")
	}
	if envelope.Data["topic"] != "help message send-dm" {
		t.Fatalf("data.topic = %v, want %q", envelope.Data["topic"], "help message send-dm")
	}
}

func TestHelpFlagRejectsUnexpectedTopicOperands(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "--help", "foo", "--json"}, IOStreams{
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
		Command string `json:"command"`
		Error   struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help message" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help message")
	}
	if envelope.Error.Code != "cli_invalid" {
		t.Fatalf("error.code = %q, want cli_invalid", envelope.Error.Code)
	}
}

func TestExplicitHelpTopicWithHelpFlagPreservesTopic(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "user", "--help", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help user" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help user")
	}
	if envelope.Data["topic"] != "help user" {
		t.Fatalf("data.topic = %v, want %q", envelope.Data["topic"], "help user")
	}
}

func TestExplicitHelpTopicWithInlineTruthyHelpFlagPreservesTopic(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "user", "--help=true", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help user" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help user")
	}
	if envelope.Data["topic"] != "help user" {
		t.Fatalf("data.topic = %v, want %q", envelope.Data["topic"], "help user")
	}
}

func TestInlineTruthyHelpFlagStillValidatesUnsupportedGlobals(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"config", "show", "--help=true", "--preview", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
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
	if envelope.Command != "help config show" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help config show")
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "preview" {
		t.Fatalf("error = %#v, want cli_invalid/preview", envelope.Error)
	}
}

func TestExplicitHelpTopicAfterLeadingPersistentFlagPreservesTopic(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json", "help", "user", "--help"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help user" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help user")
	}
}

func TestExplicitHelpValidatesGlobalsAgainstResolvedTarget(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "message", "send-dm", "--preview", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help message send-dm")
	}
	if envelope.Data["topic"] != "help message send-dm" {
		t.Fatalf("data.topic = %v, want %q", envelope.Data["topic"], "help message send-dm")
	}
}

func TestExplicitHelpMalformedInputPreservesResolvedTargetIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "--bogus", "foo", "message", "send-dm", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "help message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help message send-dm")
	}
}

func TestFileUploadPreviewUsesPreviewStageRejection(t *testing.T) {
	t.Parallel()

	filePath := filepath.Join(t.TempDir(), "upload.txt")
	if err := os.WriteFile(filePath, []byte("hello"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"file", "upload",
		"--file", filePath,
		"--text", "hello",
		"--channel-name", "bot",
		"--preview",
		"--json",
	}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Error   struct {
			Stage string `json:"stage"`
			Code  string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "file upload" {
		t.Fatalf("command = %q, want %q", envelope.Command, "file upload")
	}
	if envelope.Error.Stage != "preview" || envelope.Error.Code != "cli_invalid" {
		t.Fatalf("error = %+v, want cli_invalid/preview", envelope.Error)
	}
}

func TestRootHelpFlagPreservesInvalidTopicOperand(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"foo", "--help", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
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
	if envelope.Command != "help" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help")
	}
	if envelope.Error.Code != "cli_invalid" {
		t.Fatalf("error.code = %q, want cli_invalid", envelope.Error.Code)
	}
}

func TestRootHelpFlagIgnoresSubcommandLocalFlagsInTopicRouting(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--help", "message", "send-dm", "--email", "ann@example.com", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stdout=%q", exitCode, stdout.String())
	}

	var envelope struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help message send-dm")
	}
}

func TestRootHelpFlagPreservesInferredTopicOnMalformedHelpRequest(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--help", "message", "send-dm", "extra", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q", exitCode, stdout.String())
	}

	var envelope struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help message send-dm")
	}
}

func TestSendDMValidatesSelectorConflictBeforeAuth(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"message", "send-dm",
		"--email", "ann@example.com",
		"--user-id", "u_123",
		"--text", "hello",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &bytes.Buffer{}})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q", exitCode, stdout.String())
	}
}

func TestSendChannelValidatesSelectorConflictBeforeAuth(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"message", "send-channel",
		"--channel-name", "bot",
		"--target", "ops",
		"--text", "hello",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &bytes.Buffer{}})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q", exitCode, stdout.String())
	}
}

func TestThreadGetValidatesSelectorConflictBeforeAuth(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"thread", "get",
		"--channel-id", "c_123",
		"--channel-name", "bot",
		"--message-id", "m_root",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &bytes.Buffer{}})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q", exitCode, stdout.String())
	}
}

func TestThreadGetRejectsWhitespaceMessageIDBeforeAuth(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"thread", "get",
		"--channel-id", "c_123",
		"--message-id", "   ",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &bytes.Buffer{}})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q", exitCode, stdout.String())
	}
}

func TestFileDownloadValidatesLocalInputBeforeAuth(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"file", "download",
		"--message-id", "m_123",
		"--output", filepath.Join(t.TempDir(), "design.pdf"),
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &bytes.Buffer{}})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q", exitCode, stdout.String())
	}
}

func TestExplicitHelpPreservesConsumedFlagOperands(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "--config-dir", "--help", "user", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help user" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help user")
	}
	if envelope.Data["topic"] != "help user" {
		t.Fatalf("data.topic = %v, want %q", envelope.Data["topic"], "help user")
	}
}

func TestNamespaceHelpJSONPreservesCommandGrammar(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "user", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Data["usage"] != "pumble user [command]" {
		t.Fatalf("data.usage = %v, want %q", envelope.Data["usage"], "pumble user [command]")
	}
}

func TestNewAddonClientPreservesSavedAPIBaseURLUnderFlagOverride(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	store := configstore.NewStore(configDir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		APIBaseURL:     "https://custom.example.com",
		SavedAPIKey:    "saved-key",
		WorkspaceLabel: "primary",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	client, credentials, err := newAddonClient(&CommandContext{
		Context: context.Background(),
		Streams: IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
		Options: &GlobalOptions{
			ConfigDir: configDir,
			APIKey:    "flag-override",
		},
	})
	if err != nil {
		t.Fatalf("newAddonClient() error = %v", err)
	}
	if credentials.Source.Kind != auth.CredentialSourceEnv {
		t.Fatalf("credentials.Source.Kind = %q, want %q", credentials.Source.Kind, auth.CredentialSourceEnv)
	}
	if credentials.Profile == nil {
		t.Fatal("credentials.Profile = nil, want saved profile metadata")
	}
	if credentials.Profile.APIBaseURL != "https://custom.example.com" {
		t.Fatalf("credentials.Profile.APIBaseURL = %q, want %q", credentials.Profile.APIBaseURL, "https://custom.example.com")
	}
	if client.BaseURL() != "https://custom.example.com" {
		t.Fatalf("client.BaseURL() = %q, want %q", client.BaseURL(), "https://custom.example.com")
	}
}

func TestNewAddonClientEnvAuthRejectsBrokenSavedProfileMetadata(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	store := configstore.NewStore(configDir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		APIBaseURL:  "https://custom.example.com",
		SavedAPIKey: "saved-key",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}
	if err := os.Chmod(store.ProfilePath(), 0o644); err != nil {
		t.Fatalf("Chmod(profile) error = %v", err)
	}

	_, _, err := newAddonClient(&CommandContext{
		Context: context.Background(),
		Streams: IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
		Options: &GlobalOptions{
			ConfigDir:      configDir,
			APIKey:         "flag-override",
			APIKeyProvided: true,
		},
	})
	if err == nil {
		t.Fatal("newAddonClient() error = nil, want saved-profile validation failure")
	}
	if !strings.Contains(err.Error(), "0600") {
		t.Fatalf("newAddonClient() error = %q, want saved-profile permission failure", err.Error())
	}
}

func TestNewAddonClientEnvAuthRejectsNonPrivateDirWhenProfileIsAbsent(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	_, _, err := newAddonClient(&CommandContext{
		Context: context.Background(),
		Streams: IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
		Options: &GlobalOptions{
			ConfigDir:      configDir,
			APIKey:         "flag-override",
			APIKeyProvided: true,
		},
	})
	if err == nil {
		t.Fatal("newAddonClient() error = nil, want config-directory trust failure")
	}
	if !strings.Contains(err.Error(), "0700") {
		t.Fatalf("newAddonClient() error = %q, want 0700 trust failure", err.Error())
	}
}

func TestNewAddonClientEnvAuthRejectsBrokenSavedProfileSymlink(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.Symlink(filepath.Join(configDir, "missing-profile.json"), filepath.Join(configDir, "profile.json")); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	_, _, err := newAddonClient(&CommandContext{
		Context: context.Background(),
		Streams: IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
		Options: &GlobalOptions{
			ConfigDir:      configDir,
			APIKey:         "flag-override",
			APIKeyProvided: true,
		},
	})
	if err == nil {
		t.Fatal("newAddonClient() error = nil, want broken-profile trust failure")
	}
	if !strings.Contains(err.Error(), "symlinked paths") {
		t.Fatalf("newAddonClient() error = %q, want symlink trust failure", err.Error())
	}
}

func TestEnvAuthFailureEnvelopePreservesCredentialSourceWhenSavedMetadataLoadFails(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	store := configstore.NewStore(configDir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		APIBaseURL:  "https://example.invalid",
		SavedAPIKey: "saved-key",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}
	if err := os.Chmod(store.ProfilePath(), 0o644); err != nil {
		t.Fatalf("Chmod(profile) error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"--api-key", "flag-override",
		"message", "history",
		"--channel-id", "c_123",
		"--limit", "1",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want non-zero failure", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		CredentialSource *string `json:"credentialSource"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.CredentialSource == nil || *envelope.CredentialSource != "env" {
		t.Fatalf("credentialSource = %#v, want env", envelope.CredentialSource)
	}
}

func TestConfigValidateJSONFailurePreservesConcreteCommandIdentifier(t *testing.T) {
	t.Parallel()

	configDir := writeSavedProfile(t)
	profilePath := filepath.Join(configDir, "profile.json")
	if err := os.WriteFile(profilePath, []byte(`{"apiBaseURL":"https://example.invalid","workspaceLabel":"primary","createdAt":"2026-04-20T00:00:00Z","updatedAt":"2026-04-20T00:00:00Z"}`), 0o600); err != nil {
		t.Fatalf("WriteFile(profile) error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--config-dir", configDir, "config", "validate", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 3 {
		t.Fatalf("Execute() exitCode = %d, want 3", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string         `json:"command"`
		Mode    string         `json:"mode"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "config validate" {
		t.Fatalf("command = %q, want %q", envelope.Command, "config validate")
	}
	if envelope.Mode != "validate" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "validate")
	}
	if envelope.Data["credentialSource"] != nil {
		t.Fatalf("data.credentialSource = %v, want null", envelope.Data["credentialSource"])
	}
}

func TestDocumentedMessageSendDMPreviewReturnsConcreteCommandIdentifier(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	store := configstore.NewStore(configDir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		APIBaseURL:  "https://example.invalid",
		SavedAPIKey: "saved-key",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-dm",
		"--email", "ann@example.com",
		"--text", "hello",
		"--preview",
		"--json",
	}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command          string  `json:"command"`
		Mode             string  `json:"mode"`
		CredentialSource *string `json:"credentialSource"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message send-dm")
	}
	if envelope.Mode != "preview" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "preview")
	}
	if envelope.CredentialSource == nil || *envelope.CredentialSource != "saved" {
		t.Fatalf("credentialSource = %#v, want saved", envelope.CredentialSource)
	}
}

func TestConfigValidatePreviewFalseKeepsValidateMode(t *testing.T) {
	t.Parallel()

	configDir := writeSavedProfile(t)
	profilePath := filepath.Join(configDir, "profile.json")
	if err := os.WriteFile(profilePath, []byte(`{"apiBaseURL":"https://example.invalid","workspaceLabel":"primary","createdAt":"2026-04-20T00:00:00Z","updatedAt":"2026-04-20T00:00:00Z"}`), 0o600); err != nil {
		t.Fatalf("WriteFile(profile) error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--config-dir", configDir, "config", "validate", "--preview=false", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 3 {
		t.Fatalf("Execute() exitCode = %d, want 3", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Mode string `json:"mode"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Mode != "validate" {
		t.Fatalf("mode = %q, want %q", envelope.Mode, "validate")
	}
}

func TestConfigInitJSONReadsSavedAPIKeyFromStdin(t *testing.T) {
	originalDesktop := newConfigInitDesktopSessionStore
	originalBrowser := newConfigInitBrowserSessionStore
	newConfigInitDesktopSessionStore = func() files.SessionStore {
		return stubConfigInitSessionStore{err: errors.New("desktop missing")}
	}
	newConfigInitBrowserSessionStore = func() files.MultiSessionStore {
		return stubConfigInitMultiSessionStore{err: errors.New("browser missing")}
	}
	t.Cleanup(func() {
		newConfigInitDesktopSessionStore = originalDesktop
		newConfigInitBrowserSessionStore = originalBrowser
	})

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--config-dir", t.TempDir(), "config", "init", "--json"}, IOStreams{
		In:     strings.NewReader("saved-key\n"),
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Data    struct {
			SavedCredentialPresent bool `json:"savedCredentialPresent"`
			FileTransferSession    struct {
				DownloadReady bool     `json:"downloadReady"`
				UploadReady   bool     `json:"uploadReady"`
				Warnings      []string `json:"warnings"`
			} `json:"fileTransferSession"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "config init" {
		t.Fatalf("command = %q, want %q", envelope.Command, "config init")
	}
	if !envelope.Data.SavedCredentialPresent {
		t.Fatal("savedCredentialPresent = false, want true")
	}
	if envelope.Data.FileTransferSession.DownloadReady {
		t.Fatal("downloadReady = true, want false when no local session sources were found")
	}
	if envelope.Data.FileTransferSession.UploadReady {
		t.Fatal("uploadReady = true, want false when no local session sources were found")
	}
	if len(envelope.Data.FileTransferSession.Warnings) == 0 {
		t.Fatal("warnings = empty, want setup warning about missing local Pumble session")
	}
}

func TestConfigInitJSONReportsDownloadAndUploadSessionSources(t *testing.T) {
	originalDesktop := newConfigInitDesktopSessionStore
	originalBrowser := newConfigInitBrowserSessionStore
	newConfigInitDesktopSessionStore = func() files.SessionStore {
		return stubConfigInitSessionStore{source: files.SessionSource{
			Kind:            "desktop",
			StoreType:       "electron-leveldb",
			AuthToken:       "desktop-token",
			CookieHeader:    "AuthToken=desktop",
			WorkspaceID:     "ws_123",
			WorkspaceUserID: "wu_123",
		}}
	}
	newConfigInitBrowserSessionStore = func() files.MultiSessionStore {
		return stubConfigInitMultiSessionStore{sources: []files.SessionSource{
			{Kind: "browser", StoreType: "firefox-local-storage", CookieHeader: "AuthToken=firefox"},
		}}
	}
	t.Cleanup(func() {
		newConfigInitDesktopSessionStore = originalDesktop
		newConfigInitBrowserSessionStore = originalBrowser
	})

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--config-dir", t.TempDir(), "config", "init", "--saved-api-key", "saved-key", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Data struct {
			FileTransferSession struct {
				DownloadReady   bool `json:"downloadReady"`
				UploadReady     bool `json:"uploadReady"`
				DownloadSources []struct {
					StoreType string `json:"storeType"`
				} `json:"downloadSources"`
				UploadSources []struct {
					StoreType string `json:"storeType"`
				} `json:"uploadSources"`
			} `json:"fileTransferSession"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if !envelope.Data.FileTransferSession.DownloadReady {
		t.Fatal("downloadReady = false, want true")
	}
	if !envelope.Data.FileTransferSession.UploadReady {
		t.Fatal("uploadReady = false, want true")
	}
	if len(envelope.Data.FileTransferSession.DownloadSources) != 2 {
		t.Fatalf("len(downloadSources) = %d, want 2", len(envelope.Data.FileTransferSession.DownloadSources))
	}
	if len(envelope.Data.FileTransferSession.UploadSources) != 1 {
		t.Fatalf("len(uploadSources) = %d, want 1", len(envelope.Data.FileTransferSession.UploadSources))
	}
}

func TestUnsupportedInternalCompletionHelperReturnsStructuredFailure(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"__complete", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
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
	if envelope.Command != "__complete" {
		t.Fatalf("command = %q, want %q", envelope.Command, "__complete")
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "config" {
		t.Fatalf("error = %#v, want cli_invalid/config", envelope.Error)
	}
}

func TestUnsupportedInternalCompletionHelperHonorsLastJSONFlagValue(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json=false", "--json", "__complete"}, IOStreams{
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
		Command string `json:"command"`
		Error   struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "__complete" || envelope.Error.Code != "cli_invalid" {
		t.Fatalf("envelope = %#v, want structured cli_invalid helper failure", envelope)
	}
}

func TestRootHelpFlagInvalidTopicUsesHelpCommandIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--help", "foo", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}

	var envelope struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help")
	}
}

func TestLaterTruthyHelpFlagStillRunsUnsupportedGlobalValidation(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"config", "show", "--help=false", "--help", "--preview", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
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
	if envelope.Command != "help config show" || envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "preview" {
		t.Fatalf("envelope = %#v, want help config show cli_invalid preview failure", envelope)
	}
}

func TestParserFailureUsesEffectiveLastPreviewFlagValue(t *testing.T) {
	t.Parallel()

	configDir := writeSavedProfile(t)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{
		"--config-dir", configDir,
		"message", "send-dm",
		"--email", "ann@example.com",
		"--text", "hi",
		"--preview=false",
		"--preview",
		"--bogus-flag",
		"--json",
	}, IOStreams{Out: &stdout, ErrOut: &stderr})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Mode    string `json:"mode"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-dm" || envelope.Mode != "preview" {
		t.Fatalf("envelope = %#v, want preview-mode send-dm failure", envelope)
	}
}

func TestConfigInitRejectsUnsupportedGlobalFlags(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"config", "init", "--preview", "--api-key", "junk", "--saved-api-key", "saved", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4", exitCode)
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
	if envelope.Command != "config init" {
		t.Fatalf("command = %q, want %q", envelope.Command, "config init")
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "preview" {
		t.Fatalf("error = %#v, want cli_invalid/preview", envelope.Error)
	}
}

func TestMessageHistoryRejectsMalformedChannelIDBeforeCredentialLookup(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "history", "--channel-id", "bot", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Error   struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message history" || envelope.Error.Code != "cli_invalid" {
		t.Fatalf("envelope = %#v, want local selector failure", envelope)
	}
}

func TestMessageSendDMRejectsMalformedExplicitEmailBeforeCredentialLookup(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "send-dm", "--email", "bob", "--text", "hi", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope struct {
		Command string `json:"command"`
		Error   struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-dm" || envelope.Error.Code != "cli_invalid" {
		t.Fatalf("envelope = %#v, want local DM selector failure", envelope)
	}
}

func TestRootJSONFlagErrorReturnsFailureEnvelope(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json", "--bogus-flag"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode == 0 {
		t.Fatalf("Execute() exitCode = %d, want non-zero", exitCode)
	}
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2 for local CLI/config failure", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["ok"] != false {
		t.Fatalf("ok = %v, want false", envelope["ok"])
	}
	if envelope["command"] != "pumble" {
		t.Fatalf("command = %v, want %q", envelope["command"], "pumble")
	}
	if _, ok := envelope["credentialSource"]; !ok {
		t.Fatal("credentialSource missing, want explicit null")
	}
	errorValue, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("error = %T, want object", envelope["error"])
	}
	if errorValue["stage"] != "config" {
		t.Fatalf("error.stage = %v, want %q", errorValue["stage"], "config")
	}
	if errorValue["code"] != "cli_invalid" {
		t.Fatalf("error.code = %v, want %q", errorValue["code"], "cli_invalid")
	}
}

func TestRootJSONFlagErrorBeforeJSONStillReturnsFailureEnvelope(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--bogus-flag", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["ok"] != false {
		t.Fatalf("ok = %v, want false", envelope["ok"])
	}
	errorValue, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("error = %T, want object", envelope["error"])
	}
	if errorValue["stage"] != "config" {
		t.Fatalf("error.stage = %v, want %q", errorValue["stage"], "config")
	}
	if errorValue["code"] != "cli_invalid" {
		t.Fatalf("error.code = %v, want %q", errorValue["code"], "cli_invalid")
	}
}

func TestRootJSONDisabledByUppercaseFalseFallsBackToPlainError(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json=FALSE", "--bogus-flag"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty when JSON is disabled", stdout.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("stderr empty, want plain parser error output")
	}
}

func TestRootJSONDisabledByMixedCaseFalseFallsBackToPlainError(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json=False", "--bogus-flag"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty when JSON is disabled", stdout.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("stderr empty, want plain parser error output")
	}
}

func TestNamespaceJSONFlagErrorBeforeJSONStillReturnsFailureEnvelope(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"user", "--bogus-flag", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "user" {
		t.Fatalf("command = %v, want %q", envelope["command"], "user")
	}
	errorValue, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("error = %T, want object", envelope["error"])
	}
	if errorValue["stage"] != "config" || errorValue["code"] != "cli_invalid" {
		t.Fatalf("error = %#v, want cli_invalid/config", errorValue)
	}
}

func TestNamespaceJSONFlagErrorStillInfersConcreteLeaf(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "--bogus-flag", "send-dm", "--json"}, IOStreams{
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
		Command string `json:"command"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "message send-dm")
	}
}

func TestThreadGetRejectsExplicitZeroLimit(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"thread", "get", "--channel-id", "c_123", "--message-id", "m_root", "--limit", "0", "--json"}, IOStreams{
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
		Command string         `json:"command"`
		Error   map[string]any `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "thread get" {
		t.Fatalf("command = %q, want %q", envelope.Command, "thread get")
	}
	if envelope.Error["stage"] != "config" {
		t.Fatalf("error.stage = %v, want %q", envelope.Error["stage"], "config")
	}
}

func TestNamespaceRejectsUnexpectedTrailingArgsInJSONMode(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "typo", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["ok"] != false {
		t.Fatalf("ok = %v, want false", envelope["ok"])
	}
	errorValue, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("error = %T, want object", envelope["error"])
	}
	if errorValue["code"] != "cli_invalid" || errorValue["stage"] != "config" {
		t.Fatalf("error = %#v, want cli_invalid/config", errorValue)
	}
}

func TestConcreteLeafJSONFailurePreservesRequestedCommandIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "send-dm", "--bogus-flag", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "message send-dm")
	}
}

func TestConcreteLeafJSONFailurePreservesCommandWithFlagOperand(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--config-dir", "/tmp/pumble-config", "message", "send-dm", "--bogus", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "message send-dm")
	}
}

func TestConcreteLeafJSONFailurePreservesCommandWithMidPathInheritedFlag(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "--config-dir", "/tmp/pumble-config", "send-dm", "--bogus", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "message send-dm")
	}
}

func TestConcreteLeafJSONFailurePreservesCommandWithLeafFlagBeforeLeaf(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json", "message", "--email", "ann@example.com", "send-dm"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "message send-dm")
	}
}

func TestConcreteLeafJSONFailurePreservesConfigInitWithMidPathFlagBeforeLeaf(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json", "config", "--saved-api-key", "saved", "init", "--preview"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 4 {
		t.Fatalf("Execute() exitCode = %d, want 4", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "config init" {
		t.Fatalf("command = %v, want %q", envelope["command"], "config init")
	}
}

func TestConcreteLeafJSONFailureIgnoresLeafFlagValueNamedLikeSibling(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json", "message", "--email", "search", "send-dm"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "message send-dm")
	}
}

func TestHelpFlagWithMalformedInlinePreviewPreservesHelpCommandIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"config", "show", "--help", "--preview=maybe", "--json"}, IOStreams{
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
		Command string `json:"command"`
		Error   struct {
			Code  string `json:"code"`
			Stage string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help config show" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help config show")
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "config" {
		t.Fatalf("error = %#v, want cli_invalid/config", envelope.Error)
	}
}

func TestHelpRejectsPreviewForFileUpload(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"help", "file", "upload", "--preview", "--json"},
		{"file", "upload", "--help", "--preview", "--json"},
	} {
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := Execute(context.Background(), args, IOStreams{Out: &stdout, ErrOut: &stderr})
		if exitCode != 4 {
			t.Fatalf("Execute(%v) exitCode = %d, want 4", args, exitCode)
		}
		if stderr.Len() != 0 {
			t.Fatalf("Execute(%v) stderr = %q, want empty in JSON mode", args, stderr.String())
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
		if envelope.Command != "help file upload" {
			t.Fatalf("Execute(%v) command = %q, want %q", args, envelope.Command, "help file upload")
		}
		if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "preview" {
			t.Fatalf("Execute(%v) error = %#v, want cli_invalid/preview", args, envelope.Error)
		}
	}
}

func TestExplicitHelpPreservesInvalidInlineBoolFlagError(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "config", "show", "--json=abc"}, IOStreams{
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
		Command string `json:"command"`
		Error   struct {
			Code    string `json:"code"`
			Stage   string `json:"stage"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help config show" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help config show")
	}
	if envelope.Error.Code != "cli_invalid" || envelope.Error.Stage != "config" {
		t.Fatalf("error = %#v, want cli_invalid/config", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "invalid syntax") {
		t.Fatalf("error.message = %q, want parse-bool detail", envelope.Error.Message)
	}
}

func TestExplicitHelpPreservesUnknownFlagError(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "config", "show", "--bogus", "--json"}, IOStreams{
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
		Command string `json:"command"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help config show" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help config show")
	}
	if envelope.Error.Message != "unknown flag: --bogus" {
		t.Fatalf("error.message = %q, want unknown flag message", envelope.Error.Message)
	}
}

func TestExplicitHelpPreservesMissingFlagValueError(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "config", "show", "--json", "--api-key"}, IOStreams{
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
		Command string `json:"command"`
		Mode    string `json:"mode"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help config show" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help config show")
	}
	if envelope.Error.Message != "flag needs an argument: --api-key" {
		t.Fatalf("error.message = %q, want missing flag value message", envelope.Error.Message)
	}
}

type errWriter struct {
	err error
}

func (writer errWriter) Write(_ []byte) (int, error) {
	return 0, writer.err
}

func TestJSONErrorWriteFallsBackToStderr(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json", "--bogus-flag"}, IOStreams{
		Out:    errWriter{err: errors.New("broken pipe")},
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if !strings.Contains(stderr.String(), "unknown flag") {
		t.Fatalf("stderr = %q, want fallback parser error output", stderr.String())
	}
}

func TestJSONSuccessWriteFailureUsesGenericExitCode(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--json"}, IOStreams{
		Out:    errWriter{err: errors.New("broken pipe")},
		ErrOut: &stderr,
	})
	if exitCode != 1 {
		t.Fatalf("Execute() exitCode = %d, want 1 for output write failure", exitCode)
	}
	if !strings.Contains(stderr.String(), "broken pipe") {
		t.Fatalf("stderr = %q, want write failure text", stderr.String())
	}
}

func TestHumanHelpWriteFailureUsesGenericExitCode(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "config", "show"}, IOStreams{
		Out:    errWriter{err: errors.New("broken pipe")},
		ErrOut: &stderr,
	})
	if exitCode != 1 {
		t.Fatalf("Execute() exitCode = %d, want 1 for help write failure", exitCode)
	}
	if !strings.Contains(stderr.String(), "broken pipe") {
		t.Fatalf("stderr = %q, want write failure text", stderr.String())
	}
}

func TestMalformedInlinePreviewFalseKeepsLiveFailureMode(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "send-dm", "--email", "ann@example.com", "--text", "hi", "--preview=false", "--bogus-flag", "--json"}, IOStreams{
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
		Mode string `json:"mode"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Mode != "live" {
		t.Fatalf("mode = %q, want live when preview was explicitly disabled", envelope.Mode)
	}
}

func TestHelpFlagTreatsLeafFlagValueNamedLikeSiblingAsOperand(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "--email", "search", "send-dm", "--help", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}

	var envelope struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope.Command != "help message send-dm" {
		t.Fatalf("command = %q, want %q", envelope.Command, "help message send-dm")
	}
}

func TestUnknownRootFlagBeforeNamespacePreservesNamespaceCommandIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--config-dr", "user", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "user" {
		t.Fatalf("command = %v, want %q", envelope["command"], "user")
	}
}

func TestUnknownRootFlagBeforeConcreteCommandPreservesLeafIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--bogus-flag", "message", "send-dm", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "message send-dm")
	}
}

func TestUnknownRootFlagBeforeHelpPreservesHelpIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--bogus-flag", "help", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "help" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help")
	}
}

func TestUnknownRootFlagBeforeHelpNamespacePreservesHelpNamespaceIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--bogus-flag", "help", "user", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "help user" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help user")
	}
}

func TestHelpCommandReturnsJSONEnvelopeInJSONMode(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["ok"] != true {
		t.Fatalf("ok = %v, want true", envelope["ok"])
	}
	if envelope["command"] != "help" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help")
	}
}

func TestHelpCommandPreservesTargetCommandIdentifierInJSONMode(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "message", "send-dm", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "help message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help message send-dm")
	}
}

func TestHelpFlagRoutesThroughStructuredHelpEnvelope(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"message", "send-dm", "--help", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "help message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help message send-dm")
	}
}

func TestConfigDirLiteralHelpDoesNotBecomeHelpCommand(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--config-dir", "help", "--bogus-flag", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "pumble" {
		t.Fatalf("command = %v, want %q", envelope["command"], "pumble")
	}
}

func TestUnknownRootFlagBeforeHelpConcreteCommandPreservesHelpLeafIdentifier(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--bogus-flag", "help", "message", "send-dm", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "help message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help message send-dm")
	}
}

func TestHelpCommandPreservesTargetCommandWithMidPathInheritedFlagInJSONMode(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "message", "--config-dir", "/tmp/pumble-config", "send-dm", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "help message send-dm" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help message send-dm")
	}
}

func TestRootTextHelpShowsHelpCommandOnlyOnce(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	exitCode := Execute(context.Background(), []string{"--help"}, IOStreams{
		Out:    &stdout,
		ErrOut: &bytes.Buffer{},
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0", exitCode)
	}
	if got := strings.Count(stdout.String(), "\n  help         Help about any command\n"); got != 1 {
		t.Fatalf("help command count = %d, want 1; output=%q", got, stdout.String())
	}
}

func TestHelpCommandRejectsUnknownTargetInJSONMode(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Execute(context.Background(), []string{"help", "message", "nope", "--json"}, IOStreams{
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty in JSON mode", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["ok"] != false {
		t.Fatalf("ok = %v, want false", envelope["ok"])
	}
	if envelope["command"] != "help message" {
		t.Fatalf("command = %v, want %q", envelope["command"], "help message")
	}
	errorValue, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("error = %T, want object", envelope["error"])
	}
	if errorValue["code"] != "cli_invalid" || errorValue["stage"] != "config" {
		t.Fatalf("error = %#v, want cli_invalid/config", errorValue)
	}
}

func TestReservedRootSurfaceIncludesHelpButNotCompletion(t *testing.T) {
	t.Parallel()

	root, _ := NewRootCommand(context.Background(), IOStreams{
		Out:    &bytes.Buffer{},
		ErrOut: &bytes.Buffer{},
	})
	for _, command := range root.Commands() {
		if command.Name() == "completion" {
			t.Fatalf("root command unexpectedly exposes %q", command.Name())
		}
	}
}
