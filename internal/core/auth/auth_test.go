package auth_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/auth"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

func TestSelectorPrefersEnvironmentCredential(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := configstore.NewStore(dir, func() time.Time { return time.Unix(100, 0).UTC() })
	profile := auth.Profile{
		SavedAPIKey: "saved-key",
	}
	if err := store.SaveProfile(context.Background(), profile); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	selector := auth.Selector{
		EnvAPIKey: "env-key",
		Saved:     configstore.NewCredentialStore(store),
	}

	selected, err := selector.Select(context.Background())
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if selected.APIKey != "env-key" {
		t.Fatalf("Select() APIKey = %q, want %q", selected.APIKey, "env-key")
	}
	if selected.Source.Kind != auth.CredentialSourceEnv {
		t.Fatalf("Select() source = %q, want %q", selected.Source.Kind, auth.CredentialSourceEnv)
	}
}

func TestSelectorReadsDocumentedEnvironmentOverride(t *testing.T) {
	t.Setenv("PUMBLE_API_KEY", "env-from-process")

	dir := t.TempDir()
	store := configstore.NewStore(dir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	selector := auth.Selector{
		Saved: configstore.NewCredentialStore(store),
	}

	selected, err := selector.Select(context.Background())
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if selected.APIKey != "env-from-process" {
		t.Fatalf("Select() APIKey = %q, want %q", selected.APIKey, "env-from-process")
	}
	if selected.Source.Kind != auth.CredentialSourceEnv {
		t.Fatalf("Select() source = %q, want %q", selected.Source.Kind, auth.CredentialSourceEnv)
	}
	if selected.Source.DisplayLabel != "environment override" {
		t.Fatalf("Select() displayLabel = %q, want %q", selected.Source.DisplayLabel, "environment override")
	}
}

func TestSelectorPrefersExplicitOverrideOverProcessEnvironment(t *testing.T) {
	t.Setenv("PUMBLE_API_KEY", "env-from-process")

	selector := auth.Selector{
		EnvAPIKey:    "flag-override",
		EnvAPIKeySet: true,
	}

	selected, err := selector.Select(context.Background())
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if selected.APIKey != "flag-override" {
		t.Fatalf("Select() APIKey = %q, want %q", selected.APIKey, "flag-override")
	}
	if selected.Source.Kind != auth.CredentialSourceEnv {
		t.Fatalf("Select() source = %q, want %q", selected.Source.Kind, auth.CredentialSourceEnv)
	}
}

func TestSelectorExplicitEmptyOverrideSuppressesProcessEnvironmentFallback(t *testing.T) {
	t.Setenv("PUMBLE_API_KEY", "env-from-process")

	selector := auth.Selector{
		EnvAPIKey:    "   ",
		EnvAPIKeySet: true,
	}

	_, err := selector.Select(context.Background())
	if err == nil {
		t.Fatal("Select() error = nil, want explicit-empty override rejection")
	}
}

func TestSelectorMissingSavedProfileReturnsCredentialMissing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := configstore.NewStore(filepath.Join(dir, "missing"), func() time.Time { return time.Unix(100, 0).UTC() })
	selector := auth.Selector{Saved: configstore.NewCredentialStore(store)}

	_, err := selector.Select(context.Background())
	if err == nil {
		t.Fatal("Select() error = nil, want missing-credential failure")
	}
	var appErr *coreerrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeCredentialMissing || appErr.Stage != coreerrors.StageAuth {
		t.Fatalf("error = %#v, want credential_missing/auth", appErr)
	}
}

func TestSelectorRejectsWeakSavedPermissions(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	configDir := filepath.Join(base, "pumble-cli")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	profilePath := filepath.Join(configDir, "profile.json")
	if err := os.WriteFile(profilePath, []byte(`{"apiBaseURL":"https://example.com","savedApiKey":"saved"}`), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := configstore.NewStore(configDir, time.Now)
	selector := auth.Selector{Saved: configstore.NewCredentialStore(store)}

	_, err := selector.Select(context.Background())
	if err == nil {
		t.Fatal("Select() error = nil, want permission error")
	}
}

func TestSelectorTrimsSavedAPIKeyBeforeSelecting(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := configstore.NewStore(dir, func() time.Time { return time.Unix(100, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "  saved-key  "}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	selector := auth.Selector{Saved: configstore.NewCredentialStore(store)}
	selected, err := selector.Select(context.Background())
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if selected.APIKey != "saved-key" {
		t.Fatalf("Select() APIKey = %q, want %q", selected.APIKey, "saved-key")
	}
	if selected.Profile == nil || selected.Profile.SavedAPIKey != "saved-key" {
		t.Fatalf("Select() profile savedApiKey = %#v, want trimmed saved-key", selected.Profile)
	}
}

func TestProfileValidateRejectsNonAbsoluteAPIBaseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		apiBaseURL string
	}{
		{name: "path only", apiBaseURL: "/tmp/x"},
		{name: "host without scheme", apiBaseURL: "localhost:123"},
		{name: "scheme without host", apiBaseURL: "http://"},
		{name: "unsupported scheme", apiBaseURL: "ftp://example.com"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := (auth.Profile{APIBaseURL: testCase.apiBaseURL}).Validate()
			if err == nil {
				t.Fatalf("Validate() error = nil for apiBaseURL %q", testCase.apiBaseURL)
			}
		})
	}
}

func TestProfileValidateAcceptsAbsoluteHTTPAndHTTPSAPIBaseURL(t *testing.T) {
	t.Parallel()

	tests := []string{
		"https://pumble-api-keys.addons.marketplace.cake.com",
		"http://localhost:1234",
	}

	for _, apiBaseURL := range tests {
		t.Run(apiBaseURL, func(t *testing.T) {
			t.Parallel()

			err := (auth.Profile{
				APIBaseURL:  apiBaseURL,
				SavedAPIKey: "saved-key",
			}).Validate()
			if err != nil {
				t.Fatalf("Validate() error = %v for apiBaseURL %q", err, apiBaseURL)
			}
		})
	}
}

func TestProfileValidateAllowsMetadataOnlySavedProfile(t *testing.T) {
	t.Parallel()

	err := (auth.Profile{
		APIBaseURL:  "https://pumble-api-keys.addons.marketplace.cake.com",
		SavedAPIKey: "   ",
	}).Validate()
	if err != nil {
		t.Fatalf("Validate() error = %v, want metadata-only profile to remain valid", err)
	}
}
