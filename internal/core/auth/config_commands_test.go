package auth_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/auth"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

type stubProfileStore struct {
	dir         string
	profilePath string
	loadProfile func(context.Context) (*auth.Profile, error)
}

func (store stubProfileStore) Dir() string {
	return store.dir
}

func (store stubProfileStore) ProfilePath() string {
	return store.profilePath
}

func (store stubProfileStore) SaveProfile(context.Context, auth.Profile) error {
	return nil
}

func (store stubProfileStore) LoadProfile(ctx context.Context) (*auth.Profile, error) {
	return store.loadProfile(ctx)
}

func TestConfigInitCommandSavesTrimmedProfile(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "pumble-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("Chmod() error = %v", err)
	}
	store := configstore.NewStore(dir, func() time.Time { return time.Unix(200, 0).UTC() })

	command := auth.ConfigInitCommand{Store: store}
	result, err := command.Execute(context.Background(), auth.ConfigInitInput{
		APIKey:         "  saved-key  ",
		WorkspaceLabel: "  primary  ",
		APIBaseURL:     "https://example.com",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !result.SavedCredentialReady {
		t.Fatal("SavedCredentialReady = false, want true")
	}
	if result.WorkspaceLabel != "primary" {
		t.Fatalf("WorkspaceLabel = %q, want %q", result.WorkspaceLabel, "primary")
	}

	profile, err := store.LoadProfile(context.Background())
	if err != nil {
		t.Fatalf("LoadProfile() error = %v", err)
	}
	if profile.SavedAPIKey != "saved-key" {
		t.Fatalf("SavedAPIKey = %q, want %q", profile.SavedAPIKey, "saved-key")
	}
}

func TestConfigShowCommandReportsEnvironmentOverrideAsActiveSource(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := configstore.NewStore(dir, func() time.Time { return time.Unix(200, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		SavedAPIKey:    "saved-key",
		WorkspaceLabel: "primary",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	command := auth.ConfigShowCommand{
		Store: store,
		Selector: auth.Selector{
			EnvAPIKey: "env-key",
			Saved:     configstore.NewCredentialStore(store),
		},
	}

	result, err := command.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.ActiveCredentialSource != "env" {
		t.Fatalf("ActiveCredentialSource = %q, want %q", result.ActiveCredentialSource, "env")
	}
	if !result.SavedCredentialPresent {
		t.Fatal("SavedCredentialPresent = false, want true")
	}
}

func TestConfigShowCommandReturnsEmptyStateWhenProfileIsMissing(t *testing.T) {
	t.Parallel()

	store := stubProfileStore{
		dir:         "/tmp/pumble-cli",
		profilePath: "/tmp/pumble-cli/profile.json",
		loadProfile: func(context.Context) (*auth.Profile, error) {
			return nil, coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "saved profile is missing", os.ErrNotExist)
		},
	}

	command := auth.ConfigShowCommand{
		Store:    store,
		Selector: auth.Selector{},
	}

	result, err := command.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.ConfigDir != store.dir {
		t.Fatalf("ConfigDir = %q, want %q", result.ConfigDir, store.dir)
	}
	if result.ProfilePath == "" {
		t.Fatal("ProfilePath is empty, want visible path")
	}
	if result.APIBaseURL != auth.DefaultAPIBaseURL {
		t.Fatalf("APIBaseURL = %q, want %q", result.APIBaseURL, auth.DefaultAPIBaseURL)
	}
	if result.SavedCredentialPresent {
		t.Fatal("SavedCredentialPresent = true, want false")
	}
	if result.ActiveCredentialSource != "" {
		t.Fatalf("ActiveCredentialSource = %q, want empty", result.ActiveCredentialSource)
	}
}

func TestConfigShowCommandReturnsEmptyStateWhenConfigDirIsMissing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	missingDir := dir + "/missing"
	store := configstore.NewStore(missingDir, func() time.Time { return time.Unix(200, 0).UTC() })

	command := auth.ConfigShowCommand{
		Store:    store,
		Selector: auth.Selector{},
	}

	result, err := command.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.ConfigDir != missingDir {
		t.Fatalf("ConfigDir = %q, want %q", result.ConfigDir, missingDir)
	}
	if result.SavedCredentialPresent {
		t.Fatal("SavedCredentialPresent = true, want false")
	}
}

func TestConfigShowCommandExplicitEmptyOverrideDoesNotReportSavedAsActive(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := configstore.NewStore(dir, func() time.Time { return time.Unix(200, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		SavedAPIKey:    "saved-key",
		WorkspaceLabel: "primary",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	command := auth.ConfigShowCommand{
		Store: store,
		Selector: auth.Selector{
			EnvAPIKey:    "   ",
			EnvAPIKeySet: true,
			Saved:        configstore.NewCredentialStore(store),
		},
	}

	result, err := command.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !result.SavedCredentialPresent {
		t.Fatal("SavedCredentialPresent = false, want true")
	}
	if result.ActiveCredentialSource != "" {
		t.Fatalf("ActiveCredentialSource = %q, want empty", result.ActiveCredentialSource)
	}
}

func TestConfigValidateCommandPrefersEnvironmentCredentialSource(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := configstore.NewStore(dir, func() time.Time { return time.Unix(200, 0).UTC() })
	if err := store.SaveProfile(context.Background(), auth.Profile{
		APIBaseURL:     "https://saved.example.com",
		SavedAPIKey:    "saved-key",
		WorkspaceLabel: "primary",
	}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	command := auth.ConfigValidateCommand{
		Store: store,
		Selector: auth.Selector{
			EnvAPIKey: "env-key",
			Saved:     configstore.NewCredentialStore(store),
		},
	}

	result, source, err := command.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if source != auth.CredentialSourceEnv {
		t.Fatalf("source = %q, want %q", source, auth.CredentialSourceEnv)
	}
	if result.CredentialSource != "env" {
		t.Fatalf("CredentialSource = %q, want %q", result.CredentialSource, "env")
	}
	if result.APIBaseURL != "https://saved.example.com" {
		t.Fatalf("APIBaseURL = %q, want %q", result.APIBaseURL, "https://saved.example.com")
	}
}

func TestConfigValidateCommandWithEnvOverrideStillFailsOnInvalidSavedProfileMetadata(t *testing.T) {
	t.Parallel()

	store := stubProfileStore{
		dir:         "/tmp/pumble-cli",
		profilePath: "/tmp/pumble-cli/profile.json",
		loadProfile: func(context.Context) (*auth.Profile, error) {
			return nil, auth.ErrInvalidProfile("apiBaseURL must be a valid absolute URL")
		},
	}

	command := auth.ConfigValidateCommand{
		Store: store,
		Selector: auth.Selector{
			EnvAPIKey: "env-key",
		},
	}

	_, source, err := command.Execute(context.Background())
	if err == nil {
		t.Fatal("Execute() error = nil, want saved-profile validation failure")
	}
	if source != auth.CredentialSourceEnv {
		t.Fatalf("source = %q, want %q", source, auth.CredentialSourceEnv)
	}

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeConfigInvalid {
		t.Fatalf("error.code = %q, want %q", appErr.Code, coreerrors.CodeConfigInvalid)
	}
	if appErr.Stage != coreerrors.StageConfig {
		t.Fatalf("error.stage = %q, want %q", appErr.Stage, coreerrors.StageConfig)
	}
}

func TestReadAPIKeyInputRejectsBlankInput(t *testing.T) {
	t.Parallel()

	_, err := auth.ReadAPIKeyInput(strings.NewReader("   \n"))
	if err == nil {
		t.Fatal("ReadAPIKeyInput() error = nil, want blank-input rejection")
	}
}
