package auth

import (
	"context"
	"os"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// CredentialSourceKind identifies where the active addon credential came from.
type CredentialSourceKind string

const (
	// CredentialSourceEnv indicates that the active credential came from an invocation-scoped environment override.
	CredentialSourceEnv CredentialSourceKind = "env"
	// CredentialSourceSaved indicates that the active credential came from the saved local profile.
	CredentialSourceSaved CredentialSourceKind = "saved"
)

// CredentialSource describes the active credential source for one invocation.
type CredentialSource struct {
	Kind          CredentialSourceKind `json:"kind"`
	SecretPresent bool                 `json:"-"`
	DisplayLabel  string               `json:"displayLabel"`
}

// ActiveCredentials contains the selected addon credential and its source.
type ActiveCredentials struct {
	APIKey  string           `json:"-"`
	Source  CredentialSource `json:"source"`
	Profile *Profile         `json:"profile,omitempty"`
}

// SavedCredentialLoader loads persisted credentials from local storage.
type SavedCredentialLoader interface {
	LoadSavedCredential(ctx context.Context) (string, *Profile, error)
}

// Selector resolves the active addon credential for one command run.
type Selector struct {
	EnvAPIKey    string
	EnvAPIKeySet bool
	Saved        SavedCredentialLoader
}

// Select returns the active credential, preferring the environment override.
func (selector Selector) Select(ctx context.Context) (ActiveCredentials, error) {
	if selector.EnvAPIKeySet {
		envValue := strings.TrimSpace(selector.EnvAPIKey)
		if envValue == "" {
			return ActiveCredentials{}, coreerrors.New(
				coreerrors.CodeCredentialMissing,
				coreerrors.StageAuth,
				"explicit API key override was empty",
			)
		}
		return ActiveCredentials{
			APIKey: envValue,
			Source: CredentialSource{
				Kind:          CredentialSourceEnv,
				SecretPresent: true,
				DisplayLabel:  "environment override",
			},
		}, nil
	}

	envValue := strings.TrimSpace(selector.effectiveEnvAPIKey())
	if envValue != "" {
		return ActiveCredentials{
			APIKey: envValue,
			Source: CredentialSource{
				Kind:          CredentialSourceEnv,
				SecretPresent: true,
				DisplayLabel:  "environment override",
			},
		}, nil
	}

	if selector.Saved == nil {
		return ActiveCredentials{}, coreerrors.New(
			coreerrors.CodeCredentialMissing,
			coreerrors.StageAuth,
			"no active credential source is configured",
		)
	}

	apiKey, profile, err := selector.Saved.LoadSavedCredential(ctx)
	if err != nil {
		if isMissingSavedCredentialError(err) {
			return ActiveCredentials{}, coreerrors.New(
				coreerrors.CodeCredentialMissing,
				coreerrors.StageAuth,
				"no active credential source is configured",
			)
		}
		return ActiveCredentials{}, err
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return ActiveCredentials{}, coreerrors.New(
			coreerrors.CodeCredentialMissing,
			coreerrors.StageAuth,
			"saved profile did not contain a usable API key",
		)
	}

	return ActiveCredentials{
		APIKey: apiKey,
		Source: CredentialSource{
			Kind:          CredentialSourceSaved,
			SecretPresent: true,
			DisplayLabel:  "saved local profile",
		},
		Profile: profile,
	}, nil
}

func (selector Selector) effectiveEnvAPIKey() string {
	if value := strings.TrimSpace(selector.EnvAPIKey); value != "" {
		return value
	}
	return strings.TrimSpace(os.Getenv("PUMBLE_API_KEY"))
}

func isMissingSavedCredentialError(err error) bool {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr == nil {
		return false
	}
	return appErr.Cause != nil && os.IsNotExist(appErr.Cause)
}

// ErrInvalidProfile returns a profile validation error.
func ErrInvalidProfile(message string) error {
	return coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, message)
}
