package filehost

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// Downloader retrieves one file-host URL with an authenticated cookie header.
type Downloader struct {
	HTTPClient   *http.Client
	AllowedHosts []string
}

// Download writes one authenticated file-host response to outputPath.
func (downloader Downloader) Download(ctx context.Context, fileURL, cookieHeader, outputPath string) error {
	if err := downloader.validateDownloadURL(fileURL); err != nil {
		return err
	}
	parentDir, fileName := filepath.Dir(outputPath), filepath.Base(outputPath)
	parentFD, err := unix.Open(parentDir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to open download destination directory", err)
	}
	parentHandle := os.NewFile(uintptr(parentFD), parentDir)
	defer func() { _ = parentHandle.Close() }()
	reservationFD, err := unix.Openat(int(parentHandle.Fd()), fileName, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		if errors.Is(err, unix.EEXIST) {
			return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS, "download output path already exists")
		}
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to reserve download destination", err)
	}
	reservation := os.NewFile(uintptr(reservationFD), outputPath)
	reservedInfo, err := reservation.Stat()
	if err != nil {
		_ = reservation.Close()
		_ = os.Remove(outputPath)
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to inspect reserved download destination", err)
	}
	success := false
	defer func() {
		if !success {
			_ = reservation.Close()
			_ = os.Remove(outputPath)
		}
	}()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to create file-host request", err)
	}
	request.Header.Set("Cookie", strings.TrimSpace(cookieHeader))

	client := downloader.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	client = downloader.redirectValidatingClient(client)
	response, err := client.Do(request)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr != nil {
			var appErr *coreerrors.Error
			if coreerrors.As(urlErr.Err, &appErr) && appErr != nil {
				return appErr
			}
		}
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

	if _, err := io.Copy(reservation, response.Body); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to save downloaded file", err)
	}
	if err := reservation.Sync(); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to finalize downloaded file", err)
	}
	if currentInfo, err := os.Stat(outputPath); err != nil {
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "download destination became unavailable before final placement", err)
	} else if !os.SameFile(reservedInfo, currentInfo) {
		return coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "download destination became unsafe before final placement")
	}
	if err := reservation.Close(); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to finalize downloaded file", err)
	}
	success = true
	return nil
}

func (downloader Downloader) validateDownloadURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageDownload, "selected file does not expose a valid authenticated file-host locator", err)
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageDownload, "selected file does not expose a valid authenticated file-host locator")
	}
	if !strings.EqualFold(strings.TrimSpace(parsed.Scheme), "https") {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageDownload, "selected file does not expose an authenticated https file-host locator"),
			map[string]any{"scheme": parsed.Scheme},
		)
	}

	allowedHosts := downloader.AllowedHosts
	if len(allowedHosts) == 0 {
		allowedHosts = []string{"files.pumble.com"}
	}
	for _, allowedHost := range allowedHosts {
		if strings.EqualFold(host, strings.TrimSpace(allowedHost)) {
			return nil
		}
	}
	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageDownload, "selected file does not expose an authenticated file-host locator"),
		map[string]any{"host": host},
	)
}

func (downloader Downloader) redirectValidatingClient(client *http.Client) *http.Client {
	cloned := *client
	previousCheckRedirect := client.CheckRedirect
	cloned.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if err := downloader.validateDownloadURL(request.URL.String()); err != nil {
			return err
		}
		if previousCheckRedirect != nil {
			return previousCheckRedirect(request, via)
		}
		return nil
	}
	return &cloned
}
