package files_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type stubUploadSessionStore struct {
	source files.SessionSource
	err    error
}

func (store stubUploadSessionStore) Resolve(context.Context) (files.SessionSource, error) {
	if store.err != nil {
		return files.SessionSource{}, store.err
	}
	return store.source, nil
}

type stubMultiUploadSessionStore struct {
	sources []files.SessionSource
	err     error
}

func (store stubMultiUploadSessionStore) Resolve(context.Context) (files.SessionSource, error) {
	if store.err != nil {
		return files.SessionSource{}, store.err
	}
	if len(store.sources) == 0 {
		return files.SessionSource{}, nil
	}
	return store.sources[0], nil
}

func (store stubMultiUploadSessionStore) ResolveAll(context.Context) ([]files.SessionSource, error) {
	if store.err != nil {
		return nil, store.err
	}
	return append([]files.SessionSource(nil), store.sources...), nil
}

type stubChannelUploadRepository struct {
	stages        []string
	conversations []discovery.Conversation
	getChannelErr error
}

type stubResolvedChannelTarget struct {
	result targeting.ResolutionResult
	err    error
}

func (resolver stubResolvedChannelTarget) ResolveTargetInput(context.Context, string) (targeting.ResolutionResult, error) {
	if resolver.err != nil {
		return targeting.ResolutionResult{}, resolver.err
	}
	return resolver.result, nil
}

type stubResolvedUserTarget struct {
	result targeting.ResolutionResult
	err    error
}

func (resolver stubResolvedUserTarget) ResolveTargetInput(context.Context, string) (targeting.ResolutionResult, error) {
	if resolver.err != nil {
		return targeting.ResolutionResult{}, resolver.err
	}
	return resolver.result, nil
}

func (repository *stubChannelUploadRepository) ListConversations(context.Context) ([]discovery.Conversation, error) {
	if len(repository.conversations) > 0 {
		return repository.conversations, nil
	}
	return []discovery.Conversation{{
		Kind:        discovery.ConversationKindChannel,
		ChannelID:   "c_123",
		ChannelName: "bot",
		WorkspaceID: "ws_123",
	}}, nil
}

func (repository *stubChannelUploadRepository) GetChannel(_ context.Context, channelID, channelName string) (discovery.Conversation, error) {
	return repository.getChannel(channelID, channelName)
}

func (repository *stubChannelUploadRepository) getChannel(channelID, channelName string) (discovery.Conversation, error) {
	if repository.getChannelErr != nil {
		return discovery.Conversation{}, repository.getChannelErr
	}
	if len(repository.conversations) > 0 {
		for _, conversation := range repository.conversations {
			if channelID != "" && conversation.ChannelID == channelID {
				return conversation, nil
			}
			if channelName != "" && strings.EqualFold(conversation.ChannelName, channelName) {
				return conversation, nil
			}
		}
		return discovery.Conversation{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid")
	}
	return discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot", WorkspaceID: "ws_123"}, nil
}

func (repository *stubChannelUploadRepository) GetUploadToken(context.Context, files.SessionSource, files.LocalInput) (string, error) {
	repository.stages = append(repository.stages, "token")
	return "upload-token", nil
}

func (repository *stubChannelUploadRepository) UploadBytes(context.Context, string, files.LocalInput) (files.UploadedBinary, error) {
	repository.stages = append(repository.stages, "bytes")
	return files.UploadedBinary{Original: map[string]any{"id": "original"}}, nil
}

func (repository *stubChannelUploadRepository) CompleteUpload(context.Context, files.SessionSource, files.UploadedBinary) (files.Reference, error) {
	repository.stages = append(repository.stages, "finalize")
	return files.Reference{FileID: "f_123", Name: "design.pdf"}, nil
}

func (repository *stubChannelUploadRepository) SendChannelUploadedMessage(context.Context, files.SessionSource, string, string, string, files.Reference) (targeting.MessageReference, error) {
	repository.stages = append(repository.stages, "send")
	return targeting.MessageReference{MessageID: "m_123", ConversationKind: "channel", ChannelID: "c_123", ChannelName: "bot"}, nil
}

type stubThreadUploadRepository struct {
	message files.SourceMessageSnapshot
	channel discovery.Conversation
}

func (repository stubThreadUploadRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	if repository.channel.ChannelID != "" || repository.channel.ChannelName != "" || repository.channel.WorkspaceID != "" || repository.channel.Kind != "" {
		return repository.channel, nil
	}
	return discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot", WorkspaceID: "ws_123"}, nil
}

func (repository stubThreadUploadRepository) FetchMessage(context.Context, string, string, string) (files.SourceMessageSnapshot, error) {
	if repository.message.ID != "" || repository.message.ThreadRootMessageID != "" {
		return repository.message, nil
	}
	return files.SourceMessageSnapshot{ID: "m_root", ChannelID: "c_123"}, nil
}

func (stubThreadUploadRepository) GetUploadToken(context.Context, files.SessionSource, files.LocalInput) (string, error) {
	return "upload-token", nil
}

func (stubThreadUploadRepository) UploadBytes(context.Context, string, files.LocalInput) (files.UploadedBinary, error) {
	return files.UploadedBinary{Original: map[string]any{"id": "original"}}, nil
}

func (stubThreadUploadRepository) CompleteUpload(context.Context, files.SessionSource, files.UploadedBinary) (files.Reference, error) {
	return files.Reference{FileID: "f_123", Name: "design.pdf"}, nil
}

func (stubThreadUploadRepository) SendThreadReplyUploadedMessage(_ context.Context, _ files.SessionSource, messageRef targeting.MessageReference, _ string, _ files.Reference) (targeting.MessageReference, error) {
	threadRootID := messageRef.MessageID
	if messageRef.ThreadRootMessageID != "" {
		threadRootID = messageRef.ThreadRootMessageID
	}
	return targeting.MessageReference{
		MessageID:           "m_reply",
		ConversationKind:    "thread_reply",
		ChannelID:           messageRef.ChannelID,
		ChannelName:         messageRef.ChannelName,
		ThreadRootMessageID: threadRootID,
	}, nil
}

type stubDirectUploadRepository struct{}

func (stubDirectUploadRepository) ListUsers(context.Context) ([]discovery.User, error) {
	return []discovery.User{{ID: "u_123", Email: "ann@example.com", Name: "Ann Morrison", WorkspaceID: "ws_123"}}, nil
}

func (stubDirectUploadRepository) GetUploadToken(context.Context, files.SessionSource, files.LocalInput) (string, error) {
	return "upload-token", nil
}

func (stubDirectUploadRepository) UploadBytes(context.Context, string, files.LocalInput) (files.UploadedBinary, error) {
	return files.UploadedBinary{Original: map[string]any{"id": "original"}}, nil
}

func (stubDirectUploadRepository) CompleteUpload(context.Context, files.SessionSource, files.UploadedBinary) (files.Reference, error) {
	return files.Reference{FileID: "f_123", Name: "design.pdf"}, nil
}

func (stubDirectUploadRepository) SendDirectMessageUploaded(context.Context, files.SessionSource, targeting.ResolvedTarget, string, files.Reference) (targeting.MessageReference, error) {
	return targeting.MessageReference{MessageID: "m_dm", ConversationKind: "dm", AuthorUserID: "u_123"}, nil
}

func TestChannelMessageUploadServiceRunsSharedStages(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	repository := &stubChannelUploadRepository{}
	service := files.ChannelMessageUploadService{
		Repository: repository,
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	result, sessionSource, err := service.Upload(context.Background(), files.ChannelMessageUploadRequest{
		FilePath:    filePath,
		Text:        "latest draft",
		ChannelName: "bot",
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if sessionSource == nil || sessionSource.Kind != "desktop" {
		t.Fatalf("sessionSource = %#v, want desktop", sessionSource)
	}
	if result.TargetKind != files.UploadTargetChannelMessage {
		t.Fatalf("result.TargetKind = %q, want channel target", result.TargetKind)
	}
	if got := repository.stages; len(got) != 4 || got[0] != "token" || got[1] != "bytes" || got[2] != "finalize" || got[3] != "send" {
		t.Fatalf("stage order = %#v, want token/bytes/finalize/send", got)
	}
}

func TestUploadServicesTagLocalValidationFailuresWithValidateLocalStage(t *testing.T) {
	t.Parallel()

	missingPath := filepath.Join(t.TempDir(), "missing.pdf")
	desktop := stubUploadSessionStore{source: files.SessionSource{
		Kind:            "desktop",
		StoreType:       "electron-leveldb",
		AuthToken:       "token",
		WorkspaceID:     "ws_123",
		WorkspaceUserID: "wu_456",
	}}

	tests := []struct {
		name string
		run  func(context.Context) error
	}{
		{
			name: "channel",
			run: func(ctx context.Context) error {
				_, _, err := (files.ChannelMessageUploadService{
					Repository:      &stubChannelUploadRepository{},
					SessionResolver: files.SessionResolutionService{Desktop: desktop},
				}).Upload(ctx, files.ChannelMessageUploadRequest{FilePath: missingPath, Text: "hello", ChannelName: "bot"})
				return err
			},
		},
		{
			name: "thread",
			run: func(ctx context.Context) error {
				_, _, err := (files.ThreadReplyUploadService{
					Repository:      stubThreadUploadRepository{},
					SessionResolver: files.SessionResolutionService{Desktop: desktop},
				}).Upload(ctx, files.ThreadReplyUploadRequest{FilePath: missingPath, Text: "hello", ChannelID: "c_123", MessageID: "m_root"})
				return err
			},
		},
		{
			name: "direct",
			run: func(ctx context.Context) error {
				_, _, err := (files.DirectMessageUploadService{
					Repository:      stubDirectUploadRepository{},
					SessionResolver: files.SessionResolutionService{Desktop: desktop},
				}).Upload(ctx, files.DirectMessageUploadRequest{FilePath: missingPath, Text: "hello", UserID: "u_123"})
				return err
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			err := testCase.run(context.Background())
			if err == nil {
				t.Fatal("Upload() error = nil, want local validation failure")
			}
			appErr := assertUploadError(t, err)
			if got := appErr.Details["uploadStage"]; got != string(files.UploadStageValidateLocal) {
				t.Fatalf("details.uploadStage = %#v, want %q", got, files.UploadStageValidateLocal)
			}
		})
	}
}

func TestThreadReplyUploadServicePreservesThreadRoot(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.ThreadReplyUploadService{
		Repository: stubThreadUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	result, _, err := service.Upload(context.Background(), files.ThreadReplyUploadRequest{
		FilePath:  filePath,
		Text:      "reply with attachment",
		ChannelID: "c_123",
		MessageID: "m_root",
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.Message.ThreadRootMessageID != "m_root" {
		t.Fatalf("result.Message.ThreadRootMessageID = %q, want %q", result.Message.ThreadRootMessageID, "m_root")
	}
}

func TestThreadReplyUploadServiceNormalizesReplyTargetToThreadRoot(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.ThreadReplyUploadService{
		Repository: stubThreadUploadRepository{
			message: files.SourceMessageSnapshot{ID: "m_child", ChannelID: "c_123", ThreadRootMessageID: "m_root"},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	result, _, err := service.Upload(context.Background(), files.ThreadReplyUploadRequest{
		FilePath:  filePath,
		Text:      "reply with attachment",
		ChannelID: "c_123",
		MessageID: "m_child",
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.Message.ThreadRootMessageID != "m_root" {
		t.Fatalf("result.Message.ThreadRootMessageID = %q, want %q", result.Message.ThreadRootMessageID, "m_root")
	}
}

func TestThreadReplyUploadServiceRejectsFetchedMessageIDMismatchBeforeUploadStages(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.ThreadReplyUploadService{
		Repository: stubThreadUploadRepository{
			message: files.SourceMessageSnapshot{ID: "m_other", ChannelID: "c_123"},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.ThreadReplyUploadRequest{
		FilePath:  filePath,
		Text:      "reply with attachment",
		ChannelID: "c_123",
		MessageID: "m_root",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want fetched-id mismatch rejection")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageResolution)
	}
}

func TestThreadReplyUploadServiceRejectsFetchedMessageWithoutIDBeforeUploadStages(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.ThreadReplyUploadService{
		Repository: stubThreadUploadRepository{
			message: files.SourceMessageSnapshot{
				ChannelID:           "c_123",
				ThreadRootMessageID: "m_root",
			},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.ThreadReplyUploadRequest{
		FilePath:  filePath,
		Text:      "reply with attachment",
		ChannelID: "c_123",
		MessageID: "m_root",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want missing-fetched-id rejection")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageResolution)
	}
}

func TestChannelMessageUploadServiceRequiresMatchingWorkspaceBeforeUploadStages(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	repository := &stubChannelUploadRepository{
		conversations: []discovery.Conversation{
			{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot", WorkspaceID: "ws_other"},
		},
	}
	service := files.ChannelMessageUploadService{
		Repository: repository,
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.ChannelMessageUploadRequest{
		FilePath:    filePath,
		Text:        "latest draft",
		ChannelName: "bot",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want missing-compatible-session rejection")
	}
	if len(repository.stages) != 0 {
		t.Fatalf("stages = %#v, want no upload stages before session resolution failure", repository.stages)
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageAuth {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageAuth)
	}
}

func TestThreadReplyUploadServiceRequiresMatchingWorkspaceBeforeUploadStages(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.ThreadReplyUploadService{
		Repository: stubThreadUploadRepository{
			channel: discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot", WorkspaceID: "ws_other"},
			message: files.SourceMessageSnapshot{ID: "m_root", ChannelID: "c_123"},
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.ThreadReplyUploadRequest{
		FilePath:  filePath,
		Text:      "reply with attachment",
		ChannelID: "c_123",
		MessageID: "m_root",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want missing-compatible-session rejection")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageAuth {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageAuth)
	}
}

func TestThreadReplyUploadServiceRejectsConflictingChannelSelectors(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.ThreadReplyUploadService{
		Repository: stubThreadUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.ThreadReplyUploadRequest{
		FilePath:    filePath,
		Text:        "reply with attachment",
		ChannelID:   "c_123",
		ChannelName: "bot",
		MessageID:   "m_root",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want conflicting-selector rejection")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageConfig {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageConfig)
	}
}

func TestDirectMessageUploadServiceResolvesVisibleUser(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.DirectMessageUploadService{
		Repository: stubDirectUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	result, _, err := service.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: filePath,
		Text:     "sharing the file",
		Email:    "ann@example.com",
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.TargetKind != files.UploadTargetDirectMessage {
		t.Fatalf("result.TargetKind = %q, want direct_message", result.TargetKind)
	}
	if result.Message.MessageID != "m_dm" {
		t.Fatalf("result.Message.MessageID = %q, want %q", result.Message.MessageID, "m_dm")
	}
}

func TestDirectMessageUploadServiceRejectsNonCanonicalExplicitUserID(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.DirectMessageUploadService{
		Repository: stubDirectUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: filePath,
		Text:     "sharing the file",
		UserID:   "ann",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want invalid explicit user-id rejection")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageResolution)
	}
}

func TestResolveUploadSourceSelectsUsableBrowserCandidate(t *testing.T) {
	t.Parallel()

	source, sessionSource, err := files.DirectMessageUploadService{
		Repository: stubDirectUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Browser: stubMultiUploadSessionStore{
				sources: []files.SessionSource{
					{Kind: "browser", StoreType: "firefox-local-storage", CookieHeader: "AuthToken=cookie-only"},
					{Kind: "browser", StoreType: "chromium-leveldb", AuthToken: "token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"},
				},
			},
		},
	}.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: writeUploadFixture(t),
		Text:     "sharing the file",
		Email:    "ann@example.com",
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if sessionSource == nil || sessionSource.StoreType != "chromium-leveldb" {
		t.Fatalf("sessionSource = %#v, want upload-capable chromium source", sessionSource)
	}
	if source.Message.MessageID != "m_dm" {
		t.Fatalf("messageId = %q, want %q", source.Message.MessageID, "m_dm")
	}
}

func TestResolveUploadSourcePrefersBestUsableBrowserCandidate(t *testing.T) {
	t.Parallel()

	_, sessionSource, err := files.DirectMessageUploadService{
		Repository: stubDirectUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Browser: stubMultiUploadSessionStore{
				sources: []files.SessionSource{
					{Kind: "browser", StoreType: "firefox-local-storage", AuthToken: "token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"},
					{Kind: "browser", StoreType: "chromium-leveldb", AuthToken: "token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456", CookieHeader: "AuthToken=cookie"},
				},
			},
		},
	}.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: writeUploadFixture(t),
		Text:     "sharing the file",
		Target:   "u_123",
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if sessionSource == nil || sessionSource.StoreType != "firefox-local-storage" {
		t.Fatalf("sessionSource = %#v, want first highest-ranked usable browser source when upload scoring ignores cookies", sessionSource)
	}
}

func TestDirectMessageUploadServiceAcceptsOpaqueCanonicalTargetUserID(t *testing.T) {
	t.Parallel()

	_, _, err := files.DirectMessageUploadService{
		Repository: stubDirectUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: writeUploadFixture(t),
		Text:     "sharing the file",
		Target:   "user_owner",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want missing-workspace rejection after canonical target acceptance")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageResolution)
	}
	if got := appErr.Details["uploadStage"]; got != string(files.UploadStageResolveTarget) {
		t.Fatalf("details.uploadStage = %#v, want %q", got, files.UploadStageResolveTarget)
	}
}

func TestResolveUploadSourcePrefersWorkspaceMatchingBrowserCandidate(t *testing.T) {
	t.Parallel()

	_, sessionSource, err := files.DirectMessageUploadService{
		Repository: directUploadRepositoryUsersAndSend{users: []discovery.User{{ID: "u_123", Email: "ann@example.com", Name: "Ann", WorkspaceID: "ws_browser"}}},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_desktop",
				WorkspaceUserID: "wu_1",
			}},
			Browser: stubMultiUploadSessionStore{
				sources: []files.SessionSource{
					{Kind: "browser", StoreType: "firefox-local-storage", AuthToken: "token", WorkspaceID: "ws_browser", WorkspaceUserID: "wu_2"},
				},
			},
		},
	}.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: writeUploadFixture(t),
		Text:     "sharing the file",
		Email:    "ann@example.com",
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if sessionSource == nil || sessionSource.StoreType != "firefox-local-storage" {
		t.Fatalf("sessionSource = %#v, want workspace-matching browser source", sessionSource)
	}
}

func TestChannelMessageUploadServiceRejectsAmbiguousAliasBeforeUploadStages(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	repository := &stubChannelUploadRepository{}
	service := files.ChannelMessageUploadService{
		Repository: repository,
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
		Targets: stubResolvedChannelTarget{result: targeting.ResolutionResult{
			Status: targeting.StatusAmbiguous,
			Matches: []targeting.ResolvedTarget{
				{Kind: targeting.TargetChannel, ChannelID: "c_1", ChannelName: "bot"},
				{Kind: targeting.TargetChannel, ChannelID: "c_2", ChannelName: "ops"},
			},
		}},
	}

	_, _, err := service.Upload(context.Background(), files.ChannelMessageUploadRequest{
		FilePath: filePath,
		Text:     "latest draft",
		Target:   "deploys",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want ambiguous target failure")
	}
	if len(repository.stages) != 0 {
		t.Fatalf("stages = %#v, want no upload stages before target failure", repository.stages)
	}
	appErr := assertUploadError(t, err)
	if got := appErr.Details["uploadStage"]; got != string(files.UploadStageResolveTarget) {
		t.Fatalf("details.uploadStage = %#v, want %q", got, files.UploadStageResolveTarget)
	}
}

func TestDirectMessageUploadServiceRejectsWrongKindAliasBeforeUploadStages(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.DirectMessageUploadService{
		Repository: stubDirectUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
		Targets: stubResolvedUserTarget{result: targeting.ResolutionResult{
			Status: targeting.StatusResolved,
			Selected: targeting.ResolvedTarget{
				Kind:        targeting.TargetChannel,
				ChannelID:   "c_123",
				ChannelName: "bot",
			},
		}},
	}

	_, _, err := service.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: filePath,
		Text:     "sharing the file",
		Target:   "ann",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want wrong-kind alias failure")
	}
	appErr := assertUploadError(t, err)
	if got := appErr.Details["uploadStage"]; got != string(files.UploadStageResolveTarget) {
		t.Fatalf("details.uploadStage = %#v, want %q", got, files.UploadStageResolveTarget)
	}
}

func TestDirectMessageUploadServiceDoesNotSubstringMatchExplicitEmail(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.DirectMessageUploadService{
		Repository: stubDirectUploadRepository{},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	service.Repository = directUploadRepositoryUsers{users: []discovery.User{{ID: "u_999", Email: "ann@example.com.au", Name: "Ann AU"}}}
	_, _, err := service.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: filePath,
		Text:     "sharing the file",
		Email:    "ann@example.com",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want exact-email failure")
	}
	appErr := assertUploadError(t, err)
	if got := appErr.Details["input"]; got != "ann@example.com" {
		t.Fatalf("details.input = %#v, want ann@example.com", got)
	}
}

func TestDirectMessageUploadServiceRejectsAmbiguousExactEmailMatches(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.DirectMessageUploadService{
		Repository: directUploadRepositoryUsers{users: []discovery.User{
			{ID: "u_1", Email: "ann@example.com", Name: "Ann One", WorkspaceID: "ws_1"},
			{ID: "u_2", Email: "ann@example.com", Name: "Ann Two", WorkspaceID: "ws_2"},
		}},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_1",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: filePath,
		Text:     "sharing the file",
		Email:    "ann@example.com",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want ambiguous exact-email rejection")
	}
	appErr := assertUploadError(t, err)
	if appErr.Code != coreerrors.CodeTargetAmbiguous {
		t.Fatalf("code = %q, want %q", appErr.Code, coreerrors.CodeTargetAmbiguous)
	}
}

func TestDirectMessageUploadServiceRequiresMatchingWorkspaceBeforeUploadStages(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.DirectMessageUploadService{
		Repository: directUploadRepositoryUsers{users: []discovery.User{{ID: "u_123", Email: "ann@example.com", Name: "Ann", WorkspaceID: "ws_other"}}},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: filePath,
		Text:     "sharing the file",
		Email:    "ann@example.com",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want missing-compatible-session rejection")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageAuth {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageAuth)
	}
}

func TestDirectMessageUploadServiceRejectsUnknownRecipientWorkspaceBeforeSessionSelection(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	service := files.DirectMessageUploadService{
		Repository: directUploadRepositoryUsers{users: []discovery.User{}},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.DirectMessageUploadRequest{
		FilePath: filePath,
		Text:     "sharing the file",
		UserID:   "user_owner",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want unknown-workspace rejection")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageResolution)
	}
	if got := appErr.Details["uploadStage"]; got != string(files.UploadStageResolveTarget) {
		t.Fatalf("details.uploadStage = %#v, want %q", got, files.UploadStageResolveTarget)
	}
}

type directUploadRepositoryUsers struct {
	users []discovery.User
}

type directUploadRepositoryUsersAndSend struct {
	users []discovery.User
}

func (repository directUploadRepositoryUsers) ListUsers(context.Context) ([]discovery.User, error) {
	return repository.users, nil
}

func (repository directUploadRepositoryUsersAndSend) ListUsers(context.Context) ([]discovery.User, error) {
	return repository.users, nil
}

func (directUploadRepositoryUsers) GetUploadToken(context.Context, files.SessionSource, files.LocalInput) (string, error) {
	return "", coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "should not upload")
}

func (directUploadRepositoryUsers) UploadBytes(context.Context, string, files.LocalInput) (files.UploadedBinary, error) {
	return files.UploadedBinary{}, nil
}

func (directUploadRepositoryUsers) CompleteUpload(context.Context, files.SessionSource, files.UploadedBinary) (files.Reference, error) {
	return files.Reference{}, nil
}

func (directUploadRepositoryUsers) SendDirectMessageUploaded(context.Context, files.SessionSource, targeting.ResolvedTarget, string, files.Reference) (targeting.MessageReference, error) {
	return targeting.MessageReference{}, nil
}

func (directUploadRepositoryUsersAndSend) GetUploadToken(context.Context, files.SessionSource, files.LocalInput) (string, error) {
	return "upload-token", nil
}

func (directUploadRepositoryUsersAndSend) UploadBytes(context.Context, string, files.LocalInput) (files.UploadedBinary, error) {
	return files.UploadedBinary{Original: map[string]any{"id": "original"}}, nil
}

func (directUploadRepositoryUsersAndSend) CompleteUpload(context.Context, files.SessionSource, files.UploadedBinary) (files.Reference, error) {
	return files.Reference{FileID: "f_123", Name: "design.pdf"}, nil
}

func (directUploadRepositoryUsersAndSend) SendDirectMessageUploaded(context.Context, files.SessionSource, targeting.ResolvedTarget, string, files.Reference) (targeting.MessageReference, error) {
	return targeting.MessageReference{MessageID: "m_dm", ConversationKind: "dm"}, nil
}

func TestChannelMessageUploadServiceDoesNotSubstringMatchExplicitChannelName(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	repository := &stubChannelUploadRepository{
		conversations: []discovery.Conversation{
			{Kind: discovery.ConversationKindChannel, ChannelID: "c_456", ChannelName: "bot-dev"},
		},
	}
	service := files.ChannelMessageUploadService{
		Repository: repository,
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.ChannelMessageUploadRequest{
		FilePath:    filePath,
		Text:        "latest draft",
		ChannelName: "bot",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want exact channel-name failure")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageResolution {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageResolution)
	}
	if len(repository.stages) != 0 {
		t.Fatalf("stages = %#v, want no upload stages before exact-match failure", repository.stages)
	}
}

func TestChannelMessageUploadServicePreservesRemoteGetChannelError(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	repository := &stubChannelUploadRepository{
		getChannelErr: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "channel lookup unavailable"),
	}
	service := files.ChannelMessageUploadService{
		Repository: repository,
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}

	_, _, err := service.Upload(context.Background(), files.ChannelMessageUploadRequest{
		FilePath:    filePath,
		Text:        "latest draft",
		ChannelName: "bot",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want remote getChannel failure")
	}
	appErr := assertUploadError(t, err)
	if appErr.Code != coreerrors.CodeRemoteFailure {
		t.Fatalf("code = %q, want %q", appErr.Code, coreerrors.CodeRemoteFailure)
	}
}

func TestExecuteSharedUploadWrapsTokenStage(t *testing.T) {
	t.Parallel()

	filePath := writeUploadFixture(t)
	input, err := files.ValidateLocalInput(filePath)
	if err != nil {
		t.Fatalf("ValidateLocalInput() error = %v", err)
	}

	_, _, err = (files.ChannelMessageUploadService{
		Repository: channelUploadRepositoryError{
			err: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "token failed"),
		},
		SessionResolver: files.SessionResolutionService{
			Desktop: stubUploadSessionStore{source: files.SessionSource{
				Kind:            "desktop",
				StoreType:       "electron-leveldb",
				AuthToken:       "token",
				WorkspaceID:     "ws_123",
				WorkspaceUserID: "wu_456",
			}},
		},
	}).Upload(context.Background(), files.ChannelMessageUploadRequest{
		FilePath:    input.Path,
		Text:        "latest draft",
		ChannelName: "bot",
	})
	if err == nil {
		t.Fatal("Upload() error = nil, want upload-stage failure")
	}
	appErr := assertUploadError(t, err)
	if appErr.Stage != coreerrors.StageUpload {
		t.Fatalf("stage = %q, want %q", appErr.Stage, coreerrors.StageUpload)
	}
	if got := appErr.Details["uploadStage"]; got != string(files.UploadStageGetUploadToken) {
		t.Fatalf("details.uploadStage = %#v, want %q", got, files.UploadStageGetUploadToken)
	}
}

type channelUploadRepositoryError struct {
	err error
}

func (channelUploadRepositoryError) ListConversations(context.Context) ([]discovery.Conversation, error) {
	return []discovery.Conversation{{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot", WorkspaceID: "ws_123"}}, nil
}

func (channelUploadRepositoryError) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	return discovery.Conversation{Kind: discovery.ConversationKindChannel, ChannelID: "c_123", ChannelName: "bot", WorkspaceID: "ws_123"}, nil
}

func (repository channelUploadRepositoryError) GetUploadToken(context.Context, files.SessionSource, files.LocalInput) (string, error) {
	return "", repository.err
}

func (channelUploadRepositoryError) UploadBytes(context.Context, string, files.LocalInput) (files.UploadedBinary, error) {
	return files.UploadedBinary{}, nil
}

func (channelUploadRepositoryError) CompleteUpload(context.Context, files.SessionSource, files.UploadedBinary) (files.Reference, error) {
	return files.Reference{}, nil
}

func (channelUploadRepositoryError) SendChannelUploadedMessage(context.Context, files.SessionSource, string, string, string, files.Reference) (targeting.MessageReference, error) {
	return targeting.MessageReference{}, nil
}

func writeUploadFixture(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "design.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4 test fixture"), 0o600); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
	return path
}

func assertUploadError(t *testing.T, err error) *coreerrors.Error {
	t.Helper()

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	return appErr
}
