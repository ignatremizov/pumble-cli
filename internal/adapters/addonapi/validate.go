package addonapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/auth"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// Validator validates locally selected addon credentials without exposing the secret value.
type Validator struct{}

// Validate confirms that one active credential can build an authenticated addon request.
func (validator Validator) Validate(ctx context.Context, credentials auth.ActiveCredentials, baseURL string) (bool, string, error) {
	client := NewClient(Options{
		BaseURL:    baseURL,
		Credential: credentials,
	})

	request, err := client.NewRequest(ctx, http.MethodGet, "", nil, nil)
	if err != nil {
		return false, "", err
	}
	if strings.TrimSpace(request.Header.Get("ApiKey")) == "" {
		return false, "", coreerrors.New(
			coreerrors.CodeCredentialMissing,
			coreerrors.StageAuth,
			"active credential source did not provide a usable API key",
		)
	}

	return true, client.BaseURL(), nil
}
