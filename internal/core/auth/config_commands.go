package auth

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// ProfileStore describes the local profile persistence needed by config commands.
type ProfileStore interface {
	Dir() string
	ProfilePath() string
	SaveProfile(ctx context.Context, profile Profile) error
	LoadProfile(ctx context.Context) (*Profile, error)
}

// ConfigInitInput captures the supported config init inputs.
type ConfigInitInput struct {
	APIKey         string
	WorkspaceLabel string
	APIBaseURL     string
}

// ConfigInitResult reports the saved local profile location and visible settings.
type ConfigInitResult struct {
	ConfigDir              string                    `json:"configDir"`
	ProfilePath            string                    `json:"profilePath"`
	APIBaseURL             string                    `json:"apiBaseURL"`
	WorkspaceLabel         string                    `json:"workspaceLabel,omitempty"`
	SavedCredentialPresent bool                      `json:"savedCredentialPresent"`
	FileTransferSession    FileTransferSessionStatus `json:"fileTransferSession"`
}

// FileTransferSessionSource describes one local session source usable for file transfer.
type FileTransferSessionSource struct {
	Kind      string `json:"kind"`
	StoreType string `json:"storeType"`
}

// FileTransferSessionStatus reports whether local session-backed file transfer appears usable.
type FileTransferSessionStatus struct {
	DownloadReady   bool                        `json:"downloadReady"`
	UploadReady     bool                        `json:"uploadReady"`
	DownloadSources []FileTransferSessionSource `json:"downloadSources,omitempty"`
	UploadSources   []FileTransferSessionSource `json:"uploadSources,omitempty"`
	Warnings        []string                    `json:"warnings,omitempty"`
}

// RenderHuman renders one config init result in human-readable form.
func (result ConfigInitResult) RenderHuman(w io.Writer) error {
	downloadSources := renderSessionSources(result.FileTransferSession.DownloadSources)
	uploadSources := renderSessionSources(result.FileTransferSession.UploadSources)
	_, err := fmt.Fprintf(
		w,
		"Saved local profile\nConfig directory: %s\nProfile path: %s\nAPI base URL: %s\nWorkspace label: %s\nSaved credential ready: %t\nFile download session ready: %t\nFile download sources: %s\nFile upload session ready: %t\nFile upload sources: %s\n",
		result.ConfigDir,
		result.ProfilePath,
		result.APIBaseURL,
		renderOptionalString(result.WorkspaceLabel),
		result.SavedCredentialPresent,
		result.FileTransferSession.DownloadReady,
		downloadSources,
		result.FileTransferSession.UploadReady,
		uploadSources,
	)
	if err != nil {
		return err
	}
	for _, warning := range result.FileTransferSession.Warnings {
		if _, err := fmt.Fprintf(w, "Warning: %s\n", warning); err != nil {
			return err
		}
	}
	return nil
}

// ConfigInitCommand saves or updates the one local profile.
type ConfigInitCommand struct {
	Store ProfileStore
}

// Execute saves the requested local profile after validation and normalization.
func (command ConfigInitCommand) Execute(ctx context.Context, input ConfigInitInput) (ConfigInitResult, error) {
	if command.Store == nil {
		return ConfigInitResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "config store is required")
	}

	apiKey := strings.TrimSpace(input.APIKey)
	if apiKey == "" {
		return ConfigInitResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "saved API key is required")
	}

	profile := Profile{
		APIBaseURL:     input.APIBaseURL,
		SavedAPIKey:    apiKey,
		WorkspaceLabel: input.WorkspaceLabel,
	}
	if err := command.Store.SaveProfile(ctx, profile); err != nil {
		return ConfigInitResult{}, err
	}

	savedProfile, err := command.Store.LoadProfile(ctx)
	if err != nil {
		return ConfigInitResult{}, err
	}

	return ConfigInitResult{
		ConfigDir:              command.Store.Dir(),
		ProfilePath:            command.Store.ProfilePath(),
		APIBaseURL:             savedProfile.APIBaseURL,
		WorkspaceLabel:         savedProfile.WorkspaceLabel,
		SavedCredentialPresent: strings.TrimSpace(savedProfile.SavedAPIKey) != "",
		FileTransferSession:    FileTransferSessionStatus{},
	}, nil
}

func renderSessionSources(sources []FileTransferSessionSource) string {
	if len(sources) == 0 {
		return "(none)"
	}
	labels := make([]string, 0, len(sources))
	for _, source := range sources {
		labels = append(labels, renderSessionSourceLabel(source))
	}
	return strings.Join(labels, ", ")
}

func renderSessionSourceLabel(source FileTransferSessionSource) string {
	switch strings.TrimSpace(source.StoreType) {
	case "electron-leveldb":
		return "desktop app"
	case "firefox-local-storage":
		return "firefox"
	case "chromium-leveldb":
		return "chromium"
	default:
		if strings.TrimSpace(source.StoreType) != "" {
			return strings.TrimSpace(source.StoreType)
		}
		if strings.TrimSpace(source.Kind) != "" {
			return strings.TrimSpace(source.Kind)
		}
		return "unknown"
	}
}

// ConfigShowResult reports the visible saved-profile state without exposing secrets.
type ConfigShowResult struct {
	ConfigDir              string `json:"configDir"`
	ProfilePath            string `json:"profilePath"`
	APIBaseURL             string `json:"apiBaseURL"`
	WorkspaceLabel         string `json:"workspaceLabel,omitempty"`
	SavedCredentialPresent bool   `json:"savedCredentialPresent"`
	CredentialSource       string `json:"credentialSource,omitempty"`
}

// RenderHuman renders one config show result in human-readable form.
func (result ConfigShowResult) RenderHuman(w io.Writer) error {
	_, err := fmt.Fprintf(
		w,
		"Saved local profile\nConfig directory: %s\nProfile path: %s\nAPI base URL: %s\nWorkspace label: %s\nSaved credential present: %t\nActive credential source: %s\n",
		result.ConfigDir,
		result.ProfilePath,
		result.APIBaseURL,
		renderOptionalString(result.WorkspaceLabel),
		result.SavedCredentialPresent,
		renderOptionalString(result.CredentialSource),
	)
	return err
}

// ConfigShowCommand loads the visible local profile state.
type ConfigShowCommand struct {
	Store    ProfileStore
	Selector Selector
}

// Execute returns the visible saved-profile state and the active credential source when determinable.
func (command ConfigShowCommand) Execute(ctx context.Context) (ConfigShowResult, error) {
	if command.Store == nil {
		return ConfigShowResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "config store is required")
	}

	profileExists, err := profileFileExists(command.Store)
	if err != nil {
		return ConfigShowResult{}, err
	}

	var profile *Profile
	if profileExists {
		profile, err = command.Store.LoadProfile(ctx)
		if err != nil && !isMissingStoredProfile(err) {
			return ConfigShowResult{}, err
		}
	}

	result := ConfigShowResult{
		ConfigDir:   command.Store.Dir(),
		ProfilePath: command.Store.ProfilePath(),
		APIBaseURL:  DefaultAPIBaseURL,
	}
	if profile != nil {
		result.APIBaseURL = profile.APIBaseURL
		result.WorkspaceLabel = profile.WorkspaceLabel
		result.SavedCredentialPresent = strings.TrimSpace(profile.SavedAPIKey) != ""
		if result.SavedCredentialPresent && !command.Selector.EnvAPIKeySet {
			result.CredentialSource = string(CredentialSourceSaved)
		}
	}

	selected, err := command.Selector.Select(ctx)
	if err == nil {
		result.CredentialSource = string(selected.Source.Kind)
		if selected.Profile != nil {
			result.APIBaseURL = selected.Profile.APIBaseURL
			result.WorkspaceLabel = selected.Profile.WorkspaceLabel
			result.SavedCredentialPresent = strings.TrimSpace(selected.Profile.SavedAPIKey) != ""
		}
	}

	return result, nil
}

// ConfigValidateResult reports local credential-selection validation and request readiness.
type ConfigValidateResult struct {
	ConfigDir             string `json:"configDir,omitempty"`
	ProfilePath           string `json:"profilePath,omitempty"`
	Valid                 bool   `json:"valid"`
	CredentialSource      string `json:"credentialSource"`
	APIBaseURL            string `json:"apiBaseURL"`
	WorkspaceLabel        string `json:"workspaceLabel,omitempty"`
	SavedCredentialUsable bool   `json:"savedCredentialUsable,omitempty"`
}

// RenderHuman renders one config validate result in human-readable form.
func (result ConfigValidateResult) RenderHuman(w io.Writer) error {
	_, err := fmt.Fprintf(
		w,
		"Validation: %t\nCredential source: %s\nAPI base URL: %s\nWorkspace label: %s\nSaved credential usable: %t\n",
		result.Valid,
		result.CredentialSource,
		result.APIBaseURL,
		renderOptionalString(result.WorkspaceLabel),
		result.SavedCredentialUsable,
	)
	return err
}

// ActiveCredentialValidator validates one locally selected credential set.
type ActiveCredentialValidator interface {
	Validate(ctx context.Context, credentials ActiveCredentials, baseURL string) (bool, string, error)
}

// ConfigValidateCommand validates active credential selection and addon request construction.
type ConfigValidateCommand struct {
	Store     ProfileStore
	Selector  Selector
	Validator ActiveCredentialValidator
}

func profileFileExists(store ProfileStore) (bool, error) {
	if store == nil {
		return false, nil
	}
	if dir := strings.TrimSpace(store.Dir()); dir != "" {
		if err := validateOptionalStoreDir(dir); err != nil {
			return false, err
		}
	}
	profilePath := strings.TrimSpace(store.ProfilePath())
	if profilePath == "" {
		return false, nil
	}
	_, err := os.Lstat(profilePath)
	switch {
	case err == nil:
		return true, nil
	case os.IsNotExist(err):
		return false, nil
	default:
		return false, coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect saved profile path", err)
	}
}

func validateOptionalStoreDir(path string) error {
	lstatInfo, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect config directory", err)
	}
	if lstatInfo.Mode()&os.ModeSymlink != 0 {
		return coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config directory must not use symlinked paths")
	}
	for current := filepath.Clean(filepath.Dir(path)); ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect config directory", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config directory must not use symlinked paths")
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config directory is missing", err)
	}
	if !info.IsDir() {
		return coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config path is not a directory")
	}
	if info.Mode().Perm() != 0o700 {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config directory must use 0700 permissions"),
			map[string]any{"path": path, "mode": fmt.Sprintf("%#o", info.Mode().Perm())},
		)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat == nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect config ownership", fmt.Errorf("missing stat owner metadata"))
	}
	currentUID := os.Geteuid()
	if int(stat.Uid) != currentUID {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config storage must be owned by the local user"),
			map[string]any{"path": path, "ownerUid": int(stat.Uid), "currentUid": currentUID},
		)
	}
	return nil
}

// Execute validates the active credential source and local addon request configuration.
func (command ConfigValidateCommand) Execute(ctx context.Context) (ConfigValidateResult, CredentialSourceKind, error) {
	if command.Validator == nil {
		command.Validator = localValidator{}
	}

	credentials, err := command.Selector.Select(ctx)
	if err != nil {
		return ConfigValidateResult{}, "", err
	}

	baseURL := DefaultAPIBaseURL
	workspaceLabel := ""
	savedCredentialUsable := false
	if credentials.Profile != nil {
		baseURL = credentials.Profile.APIBaseURL
		workspaceLabel = credentials.Profile.WorkspaceLabel
		savedCredentialUsable = true
	} else if command.Store != nil {
		profileExists, profileExistsErr := profileFileExists(command.Store)
		if profileExistsErr != nil {
			return ConfigValidateResult{}, credentials.Source.Kind, profileExistsErr
		}
		if profileExists {
			profile, profileErr := command.Store.LoadProfile(ctx)
			if profileErr != nil {
				if !isMissingStoredProfile(profileErr) {
					return ConfigValidateResult{}, credentials.Source.Kind, profileErr
				}
			} else {
				baseURL = profile.APIBaseURL
				workspaceLabel = profile.WorkspaceLabel
				savedCredentialUsable = strings.TrimSpace(profile.SavedAPIKey) != ""
			}
		}
	}

	valid, resolvedBaseURL, err := command.Validator.Validate(ctx, credentials, baseURL)
	if err != nil {
		return ConfigValidateResult{}, credentials.Source.Kind, err
	}

	return ConfigValidateResult{
		Valid:                 valid,
		ConfigDir:             command.storeDir(),
		ProfilePath:           command.profilePath(),
		CredentialSource:      string(credentials.Source.Kind),
		APIBaseURL:            resolvedBaseURL,
		WorkspaceLabel:        workspaceLabel,
		SavedCredentialUsable: savedCredentialUsable,
	}, credentials.Source.Kind, nil
}

func (command ConfigValidateCommand) storeDir() string {
	if command.Store == nil {
		return ""
	}
	return command.Store.Dir()
}

func (command ConfigValidateCommand) profilePath() string {
	if command.Store == nil {
		return ""
	}
	return command.Store.ProfilePath()
}

// ReadAPIKeyInput reads one line of API-key input for config init.
func ReadAPIKeyInput(reader io.Reader) (string, error) {
	if reader == nil {
		return "", coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "saved API key is required")
	}

	value, err := bufio.NewReader(reader).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "failed to read saved API key input", err)
	}

	value = strings.TrimSpace(value)
	if value == "" {
		return "", coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "saved API key is required")
	}

	return value, nil
}

func renderOptionalString(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "(not set)"
	}
	return trimmed
}

func isMissingStoredProfile(err error) bool {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr == nil || appErr.Cause == nil {
		return false
	}
	return os.IsNotExist(appErr.Cause)
}

type localValidator struct{}

func (localValidator) Validate(_ context.Context, credentials ActiveCredentials, baseURL string) (bool, string, error) {
	if strings.TrimSpace(credentials.APIKey) == "" {
		return false, "", coreerrors.New(
			coreerrors.CodeCredentialMissing,
			coreerrors.StageAuth,
			"active credential source did not provide a usable API key",
		)
	}
	normalizedBaseURL := strings.TrimSpace(baseURL)
	if normalizedBaseURL == "" {
		normalizedBaseURL = DefaultAPIBaseURL
	}
	return true, normalizedBaseURL, nil
}
