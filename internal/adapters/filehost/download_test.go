package filehost

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
)

func TestDownloaderRejectsExternalHostBeforeSendingCookies(t *testing.T) {
	t.Parallel()

	downloader := Downloader{}
	err := downloader.Download(context.Background(), "https://example.com/file.pdf", files.SessionSource{CookieHeader: "AuthToken=cookie"}, filepath.Join(t.TempDir(), "file.pdf"))
	if err == nil {
		t.Fatal("Download() error = nil, want external-host rejection")
	}

	var appErr *coreerrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeCLIInvalid || appErr.Stage != coreerrors.StageDownload {
		t.Fatalf("appErr = %#v, want cli_invalid/download", appErr)
	}
}

func TestDownloaderRejectsInsecureHTTPFileHostURL(t *testing.T) {
	t.Parallel()

	downloader := Downloader{}
	err := downloader.Download(context.Background(), "http://files.pumble.com/file.pdf", files.SessionSource{CookieHeader: "AuthToken=cookie"}, filepath.Join(t.TempDir(), "file.pdf"))
	if err == nil {
		t.Fatal("Download() error = nil, want insecure-url rejection")
	}

	var appErr *coreerrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeCLIInvalid || appErr.Stage != coreerrors.StageDownload {
		t.Fatalf("appErr = %#v, want cli_invalid/download", appErr)
	}
}

func TestDownloaderAllowsConfiguredAuthenticatedHost(t *testing.T) {
	t.Parallel()

	var seenCookie string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCookie = r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="file.pdf"`)
		_, _ = w.Write([]byte("%PDF-1.4\n"))
	}))
	defer server.Close()

	downloader := Downloader{
		AllowedHosts: []string{"127.0.0.1"},
		HTTPClient:   server.Client(),
	}
	outputPath := filepath.Join(t.TempDir(), "file.pdf")
	if err := downloader.Download(context.Background(), server.URL+"/file.pdf", files.SessionSource{CookieHeader: "AuthToken=cookie"}, outputPath); err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if seenCookie != "AuthToken=cookie" {
		t.Fatalf("seenCookie = %q, want %q", seenCookie, "AuthToken=cookie")
	}
}

func TestDownloaderRejectsRedirectToExternalHost(t *testing.T) {
	t.Parallel()

	redirected := false
	redirectTarget := "https://example.com/file.pdf"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected = true
		http.Redirect(w, r, redirectTarget, http.StatusFound)
	}))
	defer server.Close()

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse(server.URL) error = %v", err)
	}
	downloader := Downloader{
		AllowedHosts: []string{parsed.Hostname()},
		HTTPClient:   server.Client(),
	}
	err = downloader.Download(context.Background(), server.URL+"/file.pdf", files.SessionSource{CookieHeader: "AuthToken=cookie"}, filepath.Join(t.TempDir(), "file.pdf"))
	if err == nil {
		t.Fatal("Download() error = nil, want redirected-host rejection")
	}
	if !redirected {
		t.Fatal("redirect handler was not called")
	}

	var appErr *coreerrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeCLIInvalid || appErr.Stage != coreerrors.StageDownload {
		t.Fatalf("appErr = %#v, want cli_invalid/download", appErr)
	}
}

func TestDownloaderRejectsTextPlainErrorBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("permission denied"))
	}))
	defer server.Close()

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse(server.URL) error = %v", err)
	}
	downloader := Downloader{
		AllowedHosts: []string{parsed.Hostname()},
		HTTPClient:   server.Client(),
	}
	err = downloader.Download(context.Background(), server.URL+"/file.pdf", files.SessionSource{CookieHeader: "AuthToken=cookie"}, filepath.Join(t.TempDir(), "file.pdf"))
	if err == nil {
		t.Fatal("Download() error = nil, want text/plain rejection")
	}

	var appErr *coreerrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeRemoteFailure || appErr.Stage != coreerrors.StageDownload {
		t.Fatalf("appErr = %#v, want remote_failure/download", appErr)
	}
}
