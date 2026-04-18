package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ignat/pumble-cli/internal/cli"
)

func TestConfigAndAliasLifecycleJSON(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")

	run := func(args ...string) map[string]any {
		t.Helper()

		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := cli.Execute(context.Background(), args, cli.IOStreams{
			In:     bytes.NewBuffer(nil),
			Out:    &stdout,
			ErrOut: &stderr,
		})
		if exitCode != 0 {
			t.Fatalf("Execute(%v) exitCode = %d; stdout=%q stderr=%q", args, exitCode, stdout.String(), stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty for %v", stderr.String(), args)
		}

		var envelope map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
		}
		return envelope
	}

	initEnvelope := run("--config-dir", configDir, "config", "init", "--saved-api-key", "saved-key", "--workspace-label", "primary", "--json")
	if initEnvelope["command"] != "config init" {
		t.Fatalf("config init command = %v, want %q", initEnvelope["command"], "config init")
	}

	showEnvelope := run("--config-dir", configDir, "config", "show", "--json")
	showData := showEnvelope["data"].(map[string]any)
	if showData["activeCredentialSource"] != "saved" {
		t.Fatalf("activeCredentialSource = %v, want %q", showData["activeCredentialSource"], "saved")
	}

	validateEnvelope := run("--config-dir", configDir, "--api-key", "env-key", "config", "validate", "--json")
	if validateEnvelope["credentialSource"] != "env" {
		t.Fatalf("credentialSource = %v, want %q", validateEnvelope["credentialSource"], "env")
	}
	validateData := validateEnvelope["data"].(map[string]any)
	if validateData["credentialSource"] != "env" {
		t.Fatalf("data.credentialSource = %v, want %q", validateData["credentialSource"], "env")
	}

	addEnvelope := run("--config-dir", configDir, "alias", "add", "--kind", "user", "--alias", "ann", "--email", "ann@example.com", "--display-name", "Ann Morrison", "--json")
	if addEnvelope["command"] != "alias add" {
		t.Fatalf("alias add command = %v, want %q", addEnvelope["command"], "alias add")
	}

	listEnvelope := run("--config-dir", configDir, "alias", "list", "--json")
	listData := listEnvelope["data"].(map[string]any)
	entries := listData["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d, want 1", len(entries))
	}

	updateEnvelope := run("--config-dir", configDir, "alias", "update", "--alias", "ann", "--new-alias", "ann-m", "--display-name", "Ann M", "--json")
	updateData := updateEnvelope["data"].(map[string]any)
	entry := updateData["entry"].(map[string]any)
	if entry["alias"] != "ann-m" {
		t.Fatalf("updated alias = %v, want %q", entry["alias"], "ann-m")
	}

	removeEnvelope := run("--config-dir", configDir, "alias", "remove", "--alias", "ann-m", "--json")
	removeData := removeEnvelope["data"].(map[string]any)
	removedEntry := removeData["entry"].(map[string]any)
	if removedEntry["alias"] != "ann-m" {
		t.Fatalf("removed alias = %v, want %q", removedEntry["alias"], "ann-m")
	}
}

func TestConfigValidateJSONFailureWithoutCredential(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{"--config-dir", configDir, "config", "validate", "--json"}, cli.IOStreams{
		In:     bytes.NewBuffer(nil),
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 3 {
		t.Fatalf("Execute() exitCode = %d, want 3", exitCode)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "config validate" {
		t.Fatalf("command = %v, want %q", envelope["command"], "config validate")
	}
	if envelope["mode"] != "validate" {
		t.Fatalf("mode = %v, want %q", envelope["mode"], "validate")
	}
	errorValue := envelope["error"].(map[string]any)
	if errorValue["stage"] != "auth" {
		t.Fatalf("error.stage = %v, want %q", errorValue["stage"], "auth")
	}
}

func TestConfigShowJSONEmptyStateWithoutProfile(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{"--config-dir", configDir, "config", "show", "--json"}, cli.IOStreams{
		In:     bytes.NewBuffer(nil),
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["credentialSource"] != nil {
		t.Fatalf("credentialSource = %v, want nil for empty state", envelope["credentialSource"])
	}
	data := envelope["data"].(map[string]any)
	if data["savedCredentialPresent"] != false {
		t.Fatalf("savedCredentialPresent = %v, want false", data["savedCredentialPresent"])
	}
	if data["configDir"] != configDir {
		t.Fatalf("configDir = %v, want %q", data["configDir"], configDir)
	}
}

func TestConfigShowJSONUsesEnvelopeCredentialSourceWhenKnown(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{"--config-dir", configDir, "--api-key", "env-key", "config", "show", "--json"}, cli.IOStreams{
		In:     bytes.NewBuffer(nil),
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 0 {
		t.Fatalf("Execute() exitCode = %d, want 0; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["credentialSource"] != "env" {
		t.Fatalf("credentialSource = %v, want %q", envelope["credentialSource"], "env")
	}
	data := envelope["data"].(map[string]any)
	if data["activeCredentialSource"] != "env" {
		t.Fatalf("activeCredentialSource = %v, want %q", data["activeCredentialSource"], "env")
	}
}

func TestConfigValidateJSONUsesAddonValidatorPath(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	profilePath := filepath.Join(configDir, "profile.json")
	profile := []byte("{\n  \"apiBaseURL\": \"://bad-url\",\n  \"savedApiKey\": \"saved-key\",\n  \"createdAt\": \"2026-04-18T00:00:00Z\",\n  \"updatedAt\": \"2026-04-18T00:00:00Z\"\n}\n")
	if err := os.WriteFile(profilePath, profile, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{"--config-dir", configDir, "config", "validate", "--json"}, cli.IOStreams{
		In:     bytes.NewBuffer(nil),
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "config validate" {
		t.Fatalf("command = %v, want %q", envelope["command"], "config validate")
	}
	if envelope["mode"] != "validate" {
		t.Fatalf("mode = %v, want %q", envelope["mode"], "validate")
	}
	errorValue := envelope["error"].(map[string]any)
	if errorValue["stage"] != "config" {
		t.Fatalf("error.stage = %v, want %q", errorValue["stage"], "config")
	}
	if errorValue["code"] != "config_invalid" {
		t.Fatalf("error.code = %v, want %q", errorValue["code"], "config_invalid")
	}
}

func TestConfigValidateJSONWithEnvOverrideStillFailsOnInvalidSavedProfileMetadata(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	profilePath := filepath.Join(configDir, "profile.json")
	profile := []byte("{\n  \"apiBaseURL\": \"://bad-url\",\n  \"savedApiKey\": \"saved-key\",\n  \"createdAt\": \"2026-04-18T00:00:00Z\",\n  \"updatedAt\": \"2026-04-18T00:00:00Z\"\n}\n")
	if err := os.WriteFile(profilePath, profile, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{"--config-dir", configDir, "--api-key", "env-key", "config", "validate", "--json"}, cli.IOStreams{
		In:     bytes.NewBuffer(nil),
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["credentialSource"] != "env" {
		t.Fatalf("credentialSource = %v, want %q", envelope["credentialSource"], "env")
	}
	errorValue := envelope["error"].(map[string]any)
	if errorValue["stage"] != "config" {
		t.Fatalf("error.stage = %v, want %q", errorValue["stage"], "config")
	}
	if errorValue["code"] != "config_invalid" {
		t.Fatalf("error.code = %v, want %q", errorValue["code"], "config_invalid")
	}
}

func TestConfigInitJSONRejectsExplicitEmptySavedAPIKey(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{"--config-dir", configDir, "config", "init", "--saved-api-key", "", "--json"}, cli.IOStreams{
		In:     bytes.NewBufferString("interactive-should-not-be-read\n"),
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 2 {
		t.Fatalf("Execute() exitCode = %d, want 2; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["command"] != "config init" {
		t.Fatalf("command = %v, want %q", envelope["command"], "config init")
	}
	errorValue := envelope["error"].(map[string]any)
	if errorValue["stage"] != "config" {
		t.Fatalf("error.stage = %v, want %q", errorValue["stage"], "config")
	}
	if errorValue["code"] != "config_invalid" {
		t.Fatalf("error.code = %v, want %q", errorValue["code"], "config_invalid")
	}
}

func TestConfigValidateJSONExplicitEmptyAPIKeySuppressesEnvFallback(t *testing.T) {
	t.Setenv("PUMBLE_API_KEY", "env-from-process")
	configDir := filepath.Join(t.TempDir(), "pumble-cli")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := cli.Execute(context.Background(), []string{"--config-dir", configDir, "--api-key", "", "config", "validate", "--json"}, cli.IOStreams{
		In:     bytes.NewBuffer(nil),
		Out:    &stdout,
		ErrOut: &stderr,
	})
	if exitCode != 3 {
		t.Fatalf("Execute() exitCode = %d, want 3; stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	var envelope map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
	}
	if envelope["credentialSource"] != nil {
		t.Fatalf("credentialSource = %v, want nil because explicit empty override is unusable", envelope["credentialSource"])
	}
	errorValue := envelope["error"].(map[string]any)
	if errorValue["stage"] != "auth" {
		t.Fatalf("error.stage = %v, want %q", errorValue["stage"], "auth")
	}
	if errorValue["code"] != "credential_missing" {
		t.Fatalf("error.code = %v, want %q", errorValue["code"], "credential_missing")
	}
}

func TestConfigShowJSONExplicitEmptyAPIKeyDoesNotReportSavedAsActive(t *testing.T) {
	t.Parallel()

	configDir := filepath.Join(t.TempDir(), "pumble-cli")
	run := func(args ...string) map[string]any {
		t.Helper()

		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := cli.Execute(context.Background(), args, cli.IOStreams{
			In:     bytes.NewBuffer(nil),
			Out:    &stdout,
			ErrOut: &stderr,
		})
		if exitCode != 0 {
			t.Fatalf("Execute(%v) exitCode = %d; stdout=%q stderr=%q", args, exitCode, stdout.String(), stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty for %v", stderr.String(), args)
		}

		var envelope map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Fatalf("json.Unmarshal(stdout) error = %v; stdout=%q", err, stdout.String())
		}
		return envelope
	}

	_ = run("--config-dir", configDir, "config", "init", "--saved-api-key", "saved-key", "--workspace-label", "primary", "--json")
	showEnvelope := run("--config-dir", configDir, "--api-key", "", "config", "show", "--json")

	if showEnvelope["credentialSource"] != nil {
		t.Fatalf("credentialSource = %v, want nil for unusable explicit override", showEnvelope["credentialSource"])
	}
	showData := showEnvelope["data"].(map[string]any)
	if showData["savedCredentialPresent"] != true {
		t.Fatalf("savedCredentialPresent = %v, want true", showData["savedCredentialPresent"])
	}
	if value, ok := showData["activeCredentialSource"]; ok && value != "" {
		t.Fatalf("activeCredentialSource = %v, want empty/omitted", value)
	}
}
