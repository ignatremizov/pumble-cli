package files

import (
	"context"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// SessionSource describes one resolved local session source for file transfer.
type SessionSource struct {
	Kind            string `json:"kind"`
	StoreType       string `json:"storeType"`
	AuthToken       string `json:"-"`
	CookieHeader    string `json:"-"`
	WorkspaceID     string `json:"-"`
	WorkspaceUserID string `json:"-"`
}

// SessionStore resolves one concrete local session source.
type SessionStore interface {
	Resolve(ctx context.Context) (SessionSource, error)
}

// MultiSessionStore resolves zero or more concrete local session sources.
type MultiSessionStore interface {
	ResolveAll(ctx context.Context) ([]SessionSource, error)
}

// SessionResolutionService resolves desktop-first and browser-fallback session sources.
type SessionResolutionService struct {
	Desktop SessionStore
	Browser SessionStore
}

// ResolveDownloadSource resolves one source with a usable cookie header.
func (service SessionResolutionService) ResolveDownloadSource(ctx context.Context) (SessionSource, error) {
	return service.resolve(ctx, func(source SessionSource) bool {
		return strings.TrimSpace(source.CookieHeader) != ""
	}, "compatible local session for file download is required")
}

// ResolveUploadSource resolves one source with a usable auth token and workspace metadata.
func (service SessionResolutionService) ResolveUploadSource(ctx context.Context) (SessionSource, error) {
	return service.resolve(ctx, func(source SessionSource) bool {
		return strings.TrimSpace(source.AuthToken) != "" &&
			strings.TrimSpace(source.WorkspaceID) != "" &&
			strings.TrimSpace(source.WorkspaceUserID) != ""
	}, "compatible local session for file upload is required")
}

func (service SessionResolutionService) resolve(ctx context.Context, usable func(SessionSource) bool, message string) (SessionSource, error) {
	type candidate struct {
		name  string
		store SessionStore
	}

	candidates := []candidate{
		{name: "desktop", store: service.Desktop},
		{name: "browser", store: service.Browser},
	}
	failures := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.store == nil {
			continue
		}
		if multiStore, ok := candidate.store.(MultiSessionStore); ok {
			sources, err := multiStore.ResolveAll(ctx)
			if err != nil {
				failures = append(failures, candidate.name+": "+err.Error())
				continue
			}
			for _, source := range sources {
				if usable(source) {
					return source, nil
				}
				failures = append(failures, candidate.name+": missing required session data")
			}
			if len(sources) == 0 {
				failures = append(failures, candidate.name+": missing required session data")
			}
			continue
		}

		source, err := candidate.store.Resolve(ctx)
		if err != nil {
			failures = append(failures, candidate.name+": "+err.Error())
			continue
		}
		if usable(source) {
			return source, nil
		}
		failures = append(failures, candidate.name+": missing required session data")
	}

	return SessionSource{}, coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCredentialMissing, coreerrors.StageAuth, message),
		map[string]any{"attempts": failures},
	)
}
