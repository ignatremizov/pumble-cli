package filehost

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

func TestDownloaderRejectsExternalHostBeforeSendingCookies(t *testing.T) {
	t.Parallel()

	downloader := Downloader{}
	err := downloader.Download(context.Background(), "https://example.com/file.pdf", "AuthToken=cookie", filepath.Join(t.TempDir(), "file.pdf"))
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
	err := downloader.Download(context.Background(), "http://files.pumble.com/file.pdf", "AuthToken=cookie", filepath.Join(t.TempDir(), "file.pdf"))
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
		_, _ = w.Write([]byte("pdf"))
	}))
	defer server.Close()

	downloader := Downloader{
		AllowedHosts: []string{"127.0.0.1"},
		HTTPClient:   server.Client(),
	}
	outputPath := filepath.Join(t.TempDir(), "file.pdf")
	if err := downloader.Download(context.Background(), server.URL+"/file.pdf", "AuthToken=cookie", outputPath); err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if seenCookie != "AuthToken=cookie" {
		t.Fatalf("seenCookie = %q, want %q", seenCookie, "AuthToken=cookie")
	}
}
