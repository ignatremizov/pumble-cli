package configstore

import (
	"context"
	"os"

	"github.com/ignat/pumble-cli/internal/core/auth"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// CredentialStore loads saved addon credentials from the config store.
type CredentialStore struct {
	store *Store
}

// NewCredentialStore wraps one config store as a credential loader.
func NewCredentialStore(store *Store) *CredentialStore {
	return &CredentialStore{store: store}
}

// LoadSavedCredential reads the saved profile and returns the persisted API key.
func (credentialStore *CredentialStore) LoadSavedCredential(ctx context.Context) (string, *auth.Profile, error) {
	profile, err := credentialStore.store.LoadProfile(ctx)
	if err != nil {
		if isMissingSavedProfileError(err) {
			return "", nil, coreerrors.New(
				coreerrors.CodeCredentialMissing,
				coreerrors.StageAuth,
				"no active credential source is configured",
			)
		}
		return "", nil, err
	}
	return profile.SavedAPIKey, profile, nil
}

func isMissingSavedProfileError(err error) bool {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr == nil {
		return false
	}
	return appErr.Cause != nil && os.IsNotExist(appErr.Cause)
}
