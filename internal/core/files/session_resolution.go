package files

import (
	"context"
	"net/url"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// SessionSource describes one resolved local session source for file transfer.
type SessionSource struct {
	Kind            string          `json:"kind"`
	StoreType       string          `json:"storeType"`
	AuthToken       string          `json:"-"`
	CookieHeader    string          `json:"-"`
	Cookies         []SessionCookie `json:"-"`
	WorkspaceID     string          `json:"-"`
	WorkspaceUserID string          `json:"-"`
}

// SessionCookie preserves one browser/desktop cookie with enough metadata to
// rebuild a request-path-aware Cookie header when needed.
type SessionCookie struct {
	Name   string
	Value  string
	Domain string
	Path   string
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
		return strings.TrimSpace(source.CookieHeader) != "" || len(source.Cookies) > 0
	}, func(source SessionSource) int {
		return downloadSessionSourceScore(source, "")
	}, "compatible local session for file download is required")
}

// ResolveDownloadSourceForURL resolves one source with a usable cookie header for the requested file-host URL.
func (service SessionResolutionService) ResolveDownloadSourceForURL(ctx context.Context, rawURL string) (SessionSource, error) {
	return service.ResolveDownloadSourceForURLAndWorkspace(ctx, rawURL, "")
}

// ResolveDownloadSourceForURLAndWorkspace resolves one source with a usable cookie header for the requested
// file-host URL, preferring sources already aligned to the selected workspace when known.
func (service SessionResolutionService) ResolveDownloadSourceForURLAndWorkspace(ctx context.Context, rawURL, workspaceID string) (SessionSource, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	return service.resolve(ctx, func(source SessionSource) bool {
		if !source.HasDownloadAuthForURL(rawURL) {
			return false
		}
		if workspaceID == "" {
			return true
		}
		return strings.TrimSpace(source.WorkspaceID) == "" || strings.TrimSpace(source.WorkspaceID) == workspaceID
	}, func(source SessionSource) int {
		return downloadSessionSourceScore(source, workspaceID)
	}, "compatible local session for file download is required")
}

// ResolveUploadSource resolves one source with a usable auth token and workspace metadata.
func (service SessionResolutionService) ResolveUploadSource(ctx context.Context) (SessionSource, error) {
	return service.ResolveUploadSourceForWorkspace(ctx, "")
}

// ResolveUploadSourceForWorkspace resolves one source with a usable auth token/workspace tuple,
// preferring sources that already match the requested workspace ID when it is known.
func (service SessionResolutionService) ResolveUploadSourceForWorkspace(ctx context.Context, workspaceID string) (SessionSource, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	return service.resolve(ctx, func(source SessionSource) bool {
		return strings.TrimSpace(source.AuthToken) != "" &&
			strings.TrimSpace(source.WorkspaceID) != "" &&
			strings.TrimSpace(source.WorkspaceUserID) != "" &&
			(workspaceID == "" || strings.TrimSpace(source.WorkspaceID) == workspaceID)
	}, func(source SessionSource) int {
		return uploadSessionSourceScore(source, workspaceID)
	}, "compatible local session for file upload is required")
}

func (service SessionResolutionService) resolve(ctx context.Context, usable func(SessionSource) bool, score func(SessionSource) int, message string) (SessionSource, error) {
	type candidate struct {
		name  string
		store SessionStore
	}

	candidates := []candidate{
		{name: "desktop", store: service.Desktop},
		{name: "browser", store: service.Browser},
	}
	failures := make([]string, 0, len(candidates))
	bestSourceIndex := -1
	bestScore := -1
	bestSources := make([]SessionSource, 0, 8)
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
				if !usable(source) {
					failures = append(failures, candidate.name+": missing required session data")
					continue
				}
				bestSources = append(bestSources, source)
				sourceScore := score(source)
				if sourceScore > bestScore {
					bestSourceIndex = len(bestSources) - 1
					bestScore = sourceScore
				}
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
		if !usable(source) {
			failures = append(failures, candidate.name+": missing required session data")
			continue
		}
		bestSources = append(bestSources, source)
		sourceScore := score(source)
		if sourceScore > bestScore {
			bestSourceIndex = len(bestSources) - 1
			bestScore = sourceScore
		}
	}

	if bestSourceIndex >= 0 {
		return bestSources[bestSourceIndex], nil
	}

	return SessionSource{}, coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCredentialMissing, coreerrors.StageAuth, message),
		map[string]any{"attempts": failures},
	)
}

func uploadSessionSourceScore(source SessionSource, workspaceID string) int {
	score := 0
	if strings.TrimSpace(source.AuthToken) != "" {
		score += 4
	}
	if strings.TrimSpace(source.WorkspaceID) != "" && strings.TrimSpace(source.WorkspaceUserID) != "" {
		score += 2
	}
	if workspaceID != "" && strings.TrimSpace(source.WorkspaceID) == workspaceID {
		score += 10
	}
	return score
}

func downloadSessionSourceScore(source SessionSource, workspaceID string) int {
	score := uploadSessionSourceScore(source, workspaceID)
	if source.hasAnyDownloadAuthCookie() {
		score += 3
	}
	return score
}

// HasDownloadAuthForURL reports whether this source can authenticate a file-host request for the given URL.
func (source SessionSource) HasDownloadAuthForURL(rawURL string) bool {
	if len(source.Cookies) > 0 {
		requestPath := normalizedCookieRequestPath(rawURL)
		for _, cookie := range source.Cookies {
			if !cookieMatchesPath(cookie.Path, requestPath) {
				continue
			}
			if strings.TrimSpace(cookie.Value) == "" {
				continue
			}
			if isDownloadAuthCookieName(cookie.Name) {
				return true
			}
		}
		return false
	}
	return headerContainsDownloadAuth(strings.TrimSpace(source.CookieHeader))
}

func (source SessionSource) hasAnyDownloadAuthCookie() bool {
	if len(source.Cookies) > 0 {
		for _, cookie := range source.Cookies {
			if strings.TrimSpace(cookie.Value) == "" {
				continue
			}
			if isDownloadAuthCookieName(cookie.Name) {
				return true
			}
		}
		return false
	}
	return headerContainsDownloadAuth(strings.TrimSpace(source.CookieHeader))
}

// CookieHeaderForURL rebuilds the Cookie header for one request URL, preserving
// cookie path precedence when sessionstore captured path-scoped rows.
func (source SessionSource) CookieHeaderForURL(rawURL string) string {
	if len(source.Cookies) == 0 {
		return strings.TrimSpace(source.CookieHeader)
	}
	requestPath := normalizedCookieRequestPath(rawURL)

	pairs := make([]string, 0, len(source.Cookies))
	for _, cookie := range source.Cookies {
		if !cookieMatchesPath(cookie.Path, requestPath) {
			continue
		}
		if strings.TrimSpace(cookie.Name) == "" || strings.TrimSpace(cookie.Value) == "" {
			continue
		}
		pairs = append(pairs, strings.TrimSpace(cookie.Name)+"="+strings.TrimSpace(cookie.Value))
	}
	return strings.Join(pairs, "; ")
}

func normalizedCookieRequestPath(rawURL string) string {
	requestPath := "/"
	if trimmed := strings.TrimSpace(rawURL); trimmed != "" {
		if parsed, err := url.Parse(trimmed); err == nil {
			if path := strings.TrimSpace(parsed.EscapedPath()); path != "" {
				requestPath = path
			}
		} else if strings.HasPrefix(trimmed, "/") {
			if parsed, err := url.ParseRequestURI(trimmed); err == nil {
				if path := strings.TrimSpace(parsed.EscapedPath()); path != "" {
					requestPath = path
				}
			} else {
				requestPath = trimmed
			}
		}
	}
	requestPath = strings.TrimSpace(requestPath)
	if requestPath == "" || !strings.HasPrefix(requestPath, "/") {
		return "/"
	}
	return requestPath
}

func isDownloadAuthCookieName(name string) bool {
	name = strings.TrimSpace(name)
	return name == "AuthToken" || strings.HasPrefix(name, "AuthToken-")
}

func headerContainsDownloadAuth(header string) bool {
	for _, part := range strings.Split(header, ";") {
		name, _, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && isDownloadAuthCookieName(name) {
			return true
		}
	}
	return false
}

func cookieMatchesPath(cookiePath, requestPath string) bool {
	cookiePath = strings.TrimSpace(cookiePath)
	if cookiePath == "" || cookiePath == "/" {
		return true
	}
	if !strings.HasPrefix(cookiePath, "/") {
		cookiePath = "/" + cookiePath
	}
	if requestPath == cookiePath {
		return true
	}
	if !strings.HasPrefix(requestPath, cookiePath) {
		return false
	}
	if strings.HasSuffix(cookiePath, "/") {
		return true
	}
	if len(requestPath) == len(cookiePath) {
		return true
	}
	return requestPath[len(cookiePath)] == '/'
}
