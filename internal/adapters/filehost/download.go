package filehost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
)

// Downloader retrieves one file-host URL with an authenticated cookie header.
type Downloader struct {
	HTTPClient   *http.Client
	AllowedHosts []string
}

// Download writes one authenticated file-host response to outputPath.
func (downloader Downloader) Download(ctx context.Context, fileURL string, sessionSource files.SessionSource, outputPath string) error {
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
	tempName := ".pumble-download-" + fileName + "-" + fmt.Sprintf("%d", time.Now().UnixNano())
	reservationFD, err := unix.Openat(int(parentHandle.Fd()), tempName, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to reserve download destination", err)
	}
	reservation := os.NewFile(uintptr(reservationFD), filepath.Join(parentDir, tempName))
	_, err = reservation.Stat()
	if err != nil {
		_ = reservation.Close()
		_ = unix.Unlinkat(int(parentHandle.Fd()), tempName, 0)
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to inspect reserved download destination", err)
	}
	success := false
	defer func() {
		if !success {
			_ = reservation.Close()
			_ = unix.Unlinkat(int(parentHandle.Fd()), tempName, 0)
		}
	}()

	client := downloader.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	client = downloader.redirectValidatingClient(client)
	currentURL := strings.TrimSpace(fileURL)
	var response *http.Response
	for redirects := 0; redirects <= 10; redirects++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, currentURL, nil)
		if err != nil {
			return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to create file-host request", err)
		}
		request.Header.Set("Cookie", strings.TrimSpace(sessionSource.CookieHeaderForURL(currentURL)))
		response, err = client.Do(request)
		if err == nil {
			if response.StatusCode >= 300 && response.StatusCode < 400 {
				location := strings.TrimSpace(response.Header.Get("Location"))
				_ = response.Body.Close()
				if location == "" {
					return coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host redirect response omitted location")
				}
				nextURL, resolveErr := resolveRedirectURL(currentURL, location)
				if resolveErr != nil {
					return resolveErr
				}
				if err := downloader.validateDownloadURL(nextURL); err != nil {
					return err
				}
				currentURL = nextURL
				if redirects == 10 {
					return coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host redirected too many times")
				}
				continue
			}
			break
		}
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || urlErr == nil {
			return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host request failed", err)
		}
		var appErr *coreerrors.Error
		if coreerrors.As(urlErr.Err, &appErr) && appErr != nil {
			return appErr
		}
		if !errors.Is(urlErr.Err, http.ErrUseLastResponse) {
			return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host request failed", err)
		}
		if urlErr.URL == "" {
			return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host redirect handling failed", err)
		}
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host request failed", err)
	}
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
	if err := validateDownloadResponse(response); err != nil {
		return err
	}

	if _, err := io.Copy(reservation, response.Body); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to save downloaded file", err)
	}
	if err := reservation.Sync(); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to finalize downloaded file", err)
	}
	if err := reservation.Close(); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to finalize downloaded file", err)
	}
	if err := unix.Renameat2(int(parentHandle.Fd()), tempName, int(parentHandle.Fd()), fileName, unix.RENAME_NOREPLACE); err != nil {
		if errors.Is(err, unix.EEXIST) {
			return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS, "download output path already exists")
		}
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to finalize download destination", err)
	}
	success = true
	return nil
}

func validateDownloadResponse(response *http.Response) error {
	contentType := strings.ToLower(strings.TrimSpace(response.Header.Get("Content-Type")))
	contentDisposition := strings.TrimSpace(response.Header.Get("Content-Disposition"))
	if contentDisposition != "" {
		if _, params, err := mime.ParseMediaType(contentDisposition); err == nil && strings.TrimSpace(params["filename"]) != "" {
			return nil
		}
	}
	switch {
	case strings.Contains(contentType, "json"),
		strings.Contains(contentType, "javascript"),
		strings.Contains(contentType, "html"),
		strings.Contains(contentType, "xml"),
		strings.HasPrefix(contentType, "text/"):
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "file-host response was not a downloadable file"),
			map[string]any{"contentType": contentType},
		)
	default:
		return nil
	}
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
	cloned.CheckRedirect = func(request *http.Request, _ []*http.Request) error {
		if err := downloader.validateDownloadURL(request.URL.String()); err != nil {
			return err
		}
		return http.ErrUseLastResponse
	}
	return &cloned
}

func resolveRedirectURL(currentURL, nextURL string) (string, error) {
	base, err := url.Parse(strings.TrimSpace(currentURL))
	if err != nil {
		return "", coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to resolve file-host redirect", err)
	}
	target, err := url.Parse(strings.TrimSpace(nextURL))
	if err != nil {
		return "", coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "failed to resolve file-host redirect", err)
	}
	return base.ResolveReference(target).String(), nil
}
