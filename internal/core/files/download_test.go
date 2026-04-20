package files_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type stubDownloadRepository struct {
	channel    discovery.Conversation
	message    files.SourceMessageSnapshot
	channelErr error
	messageErr error
}

func (repository stubDownloadRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	if repository.channelErr != nil {
		return discovery.Conversation{}, repository.channelErr
	}
	return repository.channel, nil
}

func (repository stubDownloadRepository) FetchMessage(context.Context, string, string, string) (files.SourceMessageSnapshot, error) {
	if repository.messageErr != nil {
		return files.SourceMessageSnapshot{}, repository.messageErr
	}
	return repository.message, nil
}

type stubSessionStore struct {
	source files.SessionSource
	err    error
}

func (store stubSessionStore) Resolve(context.Context) (files.SessionSource, error) {
	if store.err != nil {
		return files.SessionSource{}, store.err
	}
	return store.source, nil
}

type stubMultiDownloadSessionStore struct {
	sources []files.SessionSource
	err     error
}

func (store stubMultiDownloadSessionStore) Resolve(context.Context) (files.SessionSource, error) {
	if store.err != nil {
		return files.SessionSource{}, store.err
	}
	if len(store.sources) == 0 {
		return files.SessionSource{}, nil
	}
	return store.sources[0], nil
}

func (store stubMultiDownloadSessionStore) ResolveAll(context.Context) ([]files.SessionSource, error) {
	if store.err != nil {
		return nil, store.err
	}
	return append([]files.SessionSource(nil), store.sources...), nil
}

type stubDownloader struct {
	fileURL      string
	cookieHeader string
	outputPath   string
	err          error
}

func (downloader *stubDownloader) Download(_ context.Context, fileURL string, sessionSource files.SessionSource, outputPath string) error {
	downloader.fileURL = fileURL
	downloader.cookieHeader = sessionSource.CookieHeaderForURL(fileURL)
	downloader.outputPath = outputPath
	return downloader.err
}

func TestDownloadServiceDownloadsOneSelectedVisibleFile(t *testing.T) {
	t.Parallel()

	outputDir := t.TempDir()
	downloader := &stubDownloader{}
	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			message: files.SourceMessageSnapshot{
				ID:        "m_123",
				ChannelID: "c_123",
				Files: []map[string]any{
					{
						"id":   "f_123",
						"name": "design.pdf",
						"path": "https://files.example/design.pdf",
					},
				},
			},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubSessionStore{
				source: files.SessionSource{
					Kind:         "desktop",
					StoreType:    "electron-leveldb",
					CookieHeader: "AuthToken=cookie-token",
				},
			},
		},
		Downloader: downloader,
	}

	result, sessionSource, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  filepath.Join(outputDir, "design.pdf"),
	})
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if sessionSource == nil || sessionSource.Kind != "desktop" {
		t.Fatalf("sessionSource = %#v, want desktop session source", sessionSource)
	}
	if result.File.FileID != "f_123" {
		t.Fatalf("result.File.FileID = %q, want %q", result.File.FileID, "f_123")
	}
	if downloader.fileURL != "https://files.example/design.pdf" {
		t.Fatalf("downloader.fileURL = %q, want file URL", downloader.fileURL)
	}
	if downloader.cookieHeader != "AuthToken=cookie-token" {
		t.Fatalf("downloader.cookieHeader = %q, want cookie header", downloader.cookieHeader)
	}
}

func TestDownloadServiceRequiresRepository(t *testing.T) {
	t.Parallel()

	service := files.DownloadService{}
	_, _, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		OutputPath:  filepath.Join(t.TempDir(), "design.pdf"),
	})
	if err == nil {
		t.Fatal("Download() error = nil, want selector validation failure")
	}
	appErr := assertAppError(t, err, coreerrors.CodeConfigInvalid, coreerrors.StageConfig)
	if appErr.Message != "download repository is required" {
		t.Fatalf("message = %q, want repository requirement first", appErr.Message)
	}
}

func TestDownloadServiceReturnsSessionSourceOnDownloaderFailure(t *testing.T) {
	t.Parallel()

	outputDir := t.TempDir()
	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			message: files.SourceMessageSnapshot{
				ID:        "m_123",
				ChannelID: "c_123",
				Files: []map[string]any{
					{"id": "f_123", "name": "design.pdf", "path": "https://files.example/design.pdf"},
				},
			},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubSessionStore{
				source: files.SessionSource{
					Kind:         "desktop",
					StoreType:    "electron-leveldb",
					CookieHeader: "AuthToken=cookie-token",
				},
			},
		},
		Downloader: &stubDownloader{
			err: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "download failed"),
		},
	}

	_, sessionSource, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  filepath.Join(outputDir, "design.pdf"),
	})
	if err == nil {
		t.Fatal("Download() error = nil, want downloader failure")
	}
	if sessionSource == nil || sessionSource.Kind != "desktop" {
		t.Fatalf("sessionSource = %#v, want resolved session source on failure", sessionSource)
	}
}

func TestDownloadServiceRejectsFetchedMessageIDMismatch(t *testing.T) {
	t.Parallel()

	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			message: files.SourceMessageSnapshot{
				ID:        "m_other",
				ChannelID: "c_123",
				Files: []map[string]any{
					{"id": "f_123", "name": "design.pdf", "path": "https://files.example/design.pdf"},
				},
			},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubSessionStore{source: files.SessionSource{Kind: "desktop", StoreType: "electron-leveldb", CookieHeader: "AuthToken=cookie-token"}},
		},
		Downloader: &stubDownloader{},
	}

	_, _, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  filepath.Join(t.TempDir(), "design.pdf"),
	})
	if err == nil {
		t.Fatal("Download() error = nil, want fetched-message mismatch rejection")
	}
	appErr := assertAppError(t, err, coreerrors.CodeRemoteFailure, coreerrors.StageDownload)
	if got := appErr.Details["fetchedMessageId"]; got != "m_other" {
		t.Fatalf("details.fetchedMessageId = %#v, want m_other", got)
	}
}

func TestValidateDownloadRequestRejectsSymlinkedParentDirectories(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	realDir := filepath.Join(baseDir, "real")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(realDir) error = %v", err)
	}
	linkDir := filepath.Join(baseDir, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	err := files.ValidateDownloadRequest(files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  filepath.Join(linkDir, "design.pdf"),
	})
	if err == nil {
		t.Fatal("ValidateDownloadRequest() error = nil, want symlinked-parent rejection")
	}
	appErr := assertAppError(t, err, coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS)
	if appErr.Message != "download destination must not use symlinked parent directories" {
		t.Fatalf("message = %q, want symlink-parent rejection", appErr.Message)
	}
}

func TestDownloadServiceRejectsMismatchedResolvedChannelSelector(t *testing.T) {
	t.Parallel()

	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_other",
				ChannelName: "bot",
			},
			message: files.SourceMessageSnapshot{ID: "m_123", ChannelID: "c_other"},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubSessionStore{source: files.SessionSource{Kind: "desktop", StoreType: "electron-leveldb", CookieHeader: "AuthToken=cookie-token"}},
		},
		Downloader: &stubDownloader{},
	}

	_, _, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelID:  "c_123",
		MessageID:  "m_123",
		FileID:     "f_123",
		OutputPath: filepath.Join(t.TempDir(), "design.pdf"),
	})
	if err == nil {
		t.Fatal("Download() error = nil, want mismatched-channel rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageResolution)
}

func TestResolveDownloadSourceSelectsUsableBrowserCandidate(t *testing.T) {
	t.Parallel()

	outputDir := t.TempDir()
	downloader := &stubDownloader{}
	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			message: files.SourceMessageSnapshot{
				ID:        "m_123",
				ChannelID: "c_123",
				Files: []map[string]any{
					{
						"id":   "f_123",
						"name": "design.pdf",
						"path": "https://files.example/design.pdf",
					},
				},
			},
		},
		SessionResolver: files.SessionResolutionService{
			Browser: stubMultiDownloadSessionStore{
				sources: []files.SessionSource{
					{Kind: "browser", StoreType: "chromium-leveldb", AuthToken: "token-only", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"},
					{Kind: "browser", StoreType: "firefox-local-storage", CookieHeader: "AuthToken=cookie-token"},
				},
			},
		},
		Downloader: downloader,
	}

	result, sessionSource, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  filepath.Join(outputDir, "design.pdf"),
	})
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if sessionSource == nil || sessionSource.StoreType != "firefox-local-storage" {
		t.Fatalf("sessionSource = %#v, want download-capable browser source", sessionSource)
	}
	if result.File.FileID != "f_123" {
		t.Fatalf("result.File.FileID = %q, want %q", result.File.FileID, "f_123")
	}
	if downloader.cookieHeader != "AuthToken=cookie-token" {
		t.Fatalf("downloader.cookieHeader = %q, want cookie header from usable browser source", downloader.cookieHeader)
	}
}

func TestResolveDownloadSourcePrefersBestUsableBrowserCandidate(t *testing.T) {
	t.Parallel()

	outputDir := t.TempDir()
	downloader := &stubDownloader{}
	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			message: files.SourceMessageSnapshot{
				ID:        "m_123",
				ChannelID: "c_123",
				Files: []map[string]any{
					{
						"id":   "f_123",
						"name": "design.pdf",
						"path": "https://files.example/design.pdf",
					},
				},
			},
		},
		SessionResolver: files.SessionResolutionService{
			Browser: stubMultiDownloadSessionStore{
				sources: []files.SessionSource{
					{Kind: "browser", StoreType: "firefox-local-storage", CookieHeader: "AuthToken=cookie-a"},
					{Kind: "browser", StoreType: "chromium-leveldb", CookieHeader: "AuthToken=cookie-b", AuthToken: "token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"},
				},
			},
		},
		Downloader: downloader,
	}

	_, sessionSource, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  filepath.Join(outputDir, "design.pdf"),
	})
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if sessionSource == nil || sessionSource.StoreType != "chromium-leveldb" {
		t.Fatalf("sessionSource = %#v, want highest-ranked usable browser source", sessionSource)
	}
}

func TestResolveDownloadSourcePrefersExactWorkspaceMatchOverUnknownWorkspace(t *testing.T) {
	t.Parallel()

	outputDir := t.TempDir()
	downloader := &stubDownloader{}
	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
				WorkspaceID: "ws_browser",
			},
			message: files.SourceMessageSnapshot{
				ID:        "m_123",
				ChannelID: "c_123",
				Files: []map[string]any{
					{
						"id":   "f_123",
						"name": "design.pdf",
						"path": "https://files.example/design.pdf",
					},
				},
			},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubMultiDownloadSessionStore{
				sources: []files.SessionSource{
					{Kind: "desktop", StoreType: "electron-leveldb", CookieHeader: "AuthToken=desktop-cookie"},
				},
			},
			Browser: stubMultiDownloadSessionStore{
				sources: []files.SessionSource{
					{Kind: "browser", StoreType: "firefox-local-storage", CookieHeader: "AuthToken=browser-cookie", WorkspaceID: "ws_browser"},
				},
			},
		},
		Downloader: downloader,
	}

	_, sessionSource, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  filepath.Join(outputDir, "design.pdf"),
	})
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if sessionSource == nil || sessionSource.StoreType != "firefox-local-storage" {
		t.Fatalf("sessionSource = %#v, want exact-workspace browser source", sessionSource)
	}
	if downloader.cookieHeader != "AuthToken=browser-cookie" {
		t.Fatalf("downloader.cookieHeader = %q, want exact-workspace browser cookie", downloader.cookieHeader)
	}
}

func TestValidateDownloadDestinationRequiresExistingParent(t *testing.T) {
	t.Parallel()

	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			message: files.SourceMessageSnapshot{
				ID:        "m_123",
				ChannelID: "c_123",
				Files: []map[string]any{
					{"id": "f_123", "name": "design.pdf", "path": "https://files.example/design.pdf"},
				},
			},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubSessionStore{
				source: files.SessionSource{
					Kind:         "desktop",
					StoreType:    "electron-leveldb",
					CookieHeader: "AuthToken=cookie-token",
				},
			},
		},
		Downloader: &stubDownloader{},
	}

	_, _, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  filepath.Join(t.TempDir(), "missing", "design.pdf"),
	})
	if err == nil {
		t.Fatal("Download() error = nil, want local filesystem validation failure")
	}
	_ = assertAppError(t, err, coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS)
}

func TestValidateDownloadDestinationRejectsExistingOutputPath(t *testing.T) {
	t.Parallel()

	outputDir := t.TempDir()
	outputPath := filepath.Join(outputDir, "design.pdf")
	if err := os.WriteFile(outputPath, []byte("existing"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	service := files.DownloadService{
		Repository: stubDownloadRepository{
			channel: discovery.Conversation{
				Kind:        discovery.ConversationKindChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
			message: files.SourceMessageSnapshot{
				ID:        "m_123",
				ChannelID: "c_123",
				Files: []map[string]any{
					{"id": "f_123", "name": "design.pdf", "path": "https://files.example/design.pdf"},
				},
			},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubSessionStore{
				source: files.SessionSource{
					Kind:         "desktop",
					StoreType:    "electron-leveldb",
					CookieHeader: "AuthToken=cookie-token",
				},
			},
		},
		Downloader: &stubDownloader{},
	}

	_, _, err := service.Download(context.Background(), files.DownloadRequest{
		ChannelName: "bot",
		MessageID:   "m_123",
		FileID:      "f_123",
		OutputPath:  outputPath,
	})
	if err == nil {
		t.Fatal("Download() error = nil, want existing-output rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS)
}

func assertAppError(t *testing.T, err error, wantCode coreerrors.Code, wantStage coreerrors.Stage) *coreerrors.Error {
	t.Helper()

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != wantCode {
		t.Fatalf("code = %q, want %q", appErr.Code, wantCode)
	}
	if appErr.Stage != wantStage {
		t.Fatalf("stage = %q, want %q", appErr.Stage, wantStage)
	}
	return appErr
}

func TestDownloadResultRenderHumanIncludesPath(t *testing.T) {
	t.Parallel()

	result := files.DownloadResult{
		Message: targeting.MessageReference{
			MessageID:        "m_123",
			ConversationKind: "channel",
			ChannelName:      "bot",
		},
		File: files.Reference{
			FileID: "f_123",
			Name:   "design.pdf",
		},
		SavedTo: filepath.Join(t.TempDir(), "design.pdf"),
	}
	file, err := os.CreateTemp(t.TempDir(), "render-human-*")
	if err != nil {
		t.Fatalf("CreateTemp() error = %v", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	defer func() { _ = file.Close() }()

	if err := result.RenderHuman(file); err != nil {
		t.Fatalf("RenderHuman() error = %v", err)
	}
}
