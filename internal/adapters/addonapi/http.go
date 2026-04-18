package addonapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// NewRequest builds an authenticated addon API request.
func (client *Client) NewRequest(ctx context.Context, method, endpoint string, query url.Values, body any) (*http.Request, error) {
	requestURL, err := url.Parse(client.baseURL)
	if err != nil {
		return nil, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "invalid addon API base URL", err)
	}
	requestURL.Path = path.Join(requestURL.Path, endpoint)
	if len(query) > 0 {
		requestURL.RawQuery = query.Encode()
	}

	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "failed to encode addon API request body", err)
		}
		payload = bytes.NewReader(raw)
	}

	request, err := http.NewRequestWithContext(ctx, method, requestURL.String(), payload)
	if err != nil {
		return nil, coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "failed to create addon API request", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", client.userAgent)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if client.credentials.APIKey != "" {
		request.Header.Set("ApiKey", client.credentials.APIKey)
	}
	return request, nil
}

// DoJSON performs one request and decodes a JSON response into target.
func (client *Client) DoJSON(request *http.Request, target any) error {
	response, err := client.httpClient.Do(request)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "addon API request failed", err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, fmt.Sprintf("addon API returned status %d", response.StatusCode)),
			map[string]any{"status": response.StatusCode, "body": string(body)},
		)
	}
	if target == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "failed to decode addon API response JSON", err)
	}
	return nil
}
