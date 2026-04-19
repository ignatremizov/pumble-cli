package filehost

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// Downloader retrieves one file-host URL with an authenticated cookie header.
type Downloader struct {
	HTTPClient *http.Client
}

// Download writes one authenticated file-host response to outputPath.
func (downloader Downloader) Download(ctx context.Context, fileURL, cookieHeader, outputPath string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to create file-host request", err)
	}
	request.Header.Set("Cookie", strings.TrimSpace(cookieHeader))

	client := downloader.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host request failed", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host returned a non-success status"),
			map[string]any{"status": response.StatusCode, "body": string(body)},
		)
	}

	file, err := os.Create(outputPath)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to create download destination", err)
	}
	defer func() { _ = file.Close() }()

	if _, err := io.Copy(file, response.Body); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to save downloaded file", err)
	}
	return nil
}
