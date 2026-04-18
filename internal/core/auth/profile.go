package auth

import (
	"net/url"
	"strings"
	"time"
)

// DefaultAPIBaseURL is the default addon API base URL used by the saved profile.
const DefaultAPIBaseURL = "https://pumble-api-keys.addons.marketplace.cake.com"

// Profile stores the single saved local CLI profile.
type Profile struct {
	APIBaseURL     string    `json:"apiBaseURL"`
	SavedAPIKey    string    `json:"savedApiKey,omitempty"`
	WorkspaceLabel string    `json:"workspaceLabel,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// Normalize applies default values and trims user-provided text.
func (profile Profile) Normalize(now time.Time) Profile {
	profile.APIBaseURL = strings.TrimSpace(profile.APIBaseURL)
	profile.SavedAPIKey = strings.TrimSpace(profile.SavedAPIKey)
	if profile.APIBaseURL == "" {
		profile.APIBaseURL = DefaultAPIBaseURL
	}
	profile.WorkspaceLabel = strings.TrimSpace(profile.WorkspaceLabel)
	if profile.CreatedAt.IsZero() {
		profile.CreatedAt = now.UTC()
	}
	profile.UpdatedAt = now.UTC()
	return profile
}

// Validate returns the first profile validation error.
func (profile Profile) Validate() error {
	if strings.TrimSpace(profile.APIBaseURL) == "" {
		return ErrInvalidProfile("apiBaseURL is required")
	}
	if strings.TrimSpace(profile.SavedAPIKey) == "" {
		return ErrInvalidProfile("savedApiKey is required")
	}
	parsed, err := url.ParseRequestURI(profile.APIBaseURL)
	if err != nil {
		return ErrInvalidProfile("apiBaseURL must be a valid absolute URL")
	}
	if !parsed.IsAbs() || parsed.Host == "" {
		return ErrInvalidProfile("apiBaseURL must be a valid absolute URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ErrInvalidProfile("apiBaseURL must use http or https")
	}
	return nil
}
