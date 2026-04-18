package addonapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/ignat/pumble-cli/internal/core/auth"
)

const defaultUserAgent = "pumble-cli/dev"

// HTTPDoer abstracts *http.Client for tests and later adapter methods.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client is the reusable addon API client scaffold.
type Client struct {
	baseURL     string
	credentials auth.ActiveCredentials
	httpClient  HTTPDoer
	userAgent   string
}

// Options configures one addon API client.
type Options struct {
	BaseURL    string
	Credential auth.ActiveCredentials
	HTTPClient HTTPDoer
	UserAgent  string
}

// NewClient builds one addon API client with safe defaults.
func NewClient(options Options) *Client {
	baseURL := strings.TrimRight(options.BaseURL, "/")
	if baseURL == "" && options.Credential.Profile != nil {
		baseURL = strings.TrimRight(options.Credential.Profile.APIBaseURL, "/")
	}
	if baseURL == "" {
		baseURL = auth.DefaultAPIBaseURL
	}

	httpClient := options.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}

	userAgent := strings.TrimSpace(options.UserAgent)
	if userAgent == "" {
		userAgent = defaultUserAgent
	}

	return &Client{
		baseURL:     baseURL,
		credentials: options.Credential,
		httpClient:  httpClient,
		userAgent:   userAgent,
	}
}

// BaseURL returns the normalized addon API base URL.
func (client *Client) BaseURL() string {
	return client.baseURL
}

// CredentialSource returns the selected credential metadata.
func (client *Client) CredentialSource() auth.CredentialSource {
	return client.credentials.Source
}
