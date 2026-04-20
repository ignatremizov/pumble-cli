package files

import (
	"context"
	"fmt"
	"io"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// UploadStage identifies one concrete upload step for diagnostics and tests.
type UploadStage string

const (
	// UploadStageValidateLocal validates the local file before any remote work.
	UploadStageValidateLocal UploadStage = "validate_local"
	// UploadStageResolveSession resolves one compatible local desktop/browser session.
	UploadStageResolveSession UploadStage = "resolve_session"
	// UploadStageResolveTarget resolves one explicit upload target before any remote transfer begins.
	UploadStageResolveTarget UploadStage = "resolve_target"
	// UploadStageGetUploadToken acquires one short-lived upload token.
	UploadStageGetUploadToken UploadStage = "get_upload_token"
	// UploadStageUploadBytes streams the local file bytes to the file host.
	UploadStageUploadBytes UploadStage = "upload_bytes"
	// UploadStageFinalizeUpload finalizes the uploaded file into one canonical file object.
	UploadStageFinalizeUpload UploadStage = "finalize_upload"
	// UploadStageSendChannelMessage performs the final channel-message send step.
	UploadStageSendChannelMessage UploadStage = "send_channel_message"
	// UploadStageSendThreadReply performs the final thread-reply send step.
	UploadStageSendThreadReply UploadStage = "send_thread_reply"
	// UploadStageSendDirectMessage performs the final direct-message send step.
	UploadStageSendDirectMessage UploadStage = "send_direct_message"
)

// UploadTargetKind identifies the final-send path used after file finalization.
type UploadTargetKind string

const (
	// UploadTargetChannelMessage identifies channel-message uploads.
	UploadTargetChannelMessage UploadTargetKind = "channel_message"
	// UploadTargetThreadReply identifies thread-reply uploads.
	UploadTargetThreadReply UploadTargetKind = "channel_thread_reply"
	// UploadTargetDirectMessage identifies direct-message uploads.
	UploadTargetDirectMessage UploadTargetKind = "direct_message"
)

// UploadedBinary is the intermediate uploaded-bytes shape returned before upload finalization.
type UploadedBinary struct {
	Original  map[string]any   `json:"original"`
	Thumbs    []map[string]any `json:"thumbs,omitempty"`
	Signature string           `json:"signature,omitempty"`
}

// SharedUploadRepository performs the remote stages shared by all upload targets.
type SharedUploadRepository interface {
	GetUploadToken(ctx context.Context, source SessionSource, input LocalInput) (string, error)
	UploadBytes(ctx context.Context, uploadToken string, input LocalInput) (UploadedBinary, error)
	CompleteUpload(ctx context.Context, source SessionSource, binary UploadedBinary) (Reference, error)
}

// UploadResult reports one successful staged upload and final send.
type UploadResult struct {
	TargetKind UploadTargetKind           `json:"targetKind"`
	LocalFile  LocalInput                 `json:"localFile"`
	File       Reference                  `json:"file"`
	Message    targeting.MessageReference `json:"message"`
}

// RenderHuman renders one successful upload result.
func (result UploadResult) RenderHuman(w io.Writer) error {
	if _, err := fmt.Fprintf(
		w,
		"Uploaded %s to %s as message=%s\n",
		result.LocalFile.Name,
		result.TargetKind,
		result.Message.MessageID,
	); err != nil {
		return err
	}
	_, err := fmt.Fprintf(
		w,
		"File: id=%s name=%s mimeType=%s\n",
		result.File.FileID,
		result.File.Name,
		result.File.MIMEType,
	)
	return err
}

func executeSharedUpload(ctx context.Context, repository SharedUploadRepository, source SessionSource, input LocalInput) (Reference, error) {
	if repository == nil {
		return Reference{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "upload repository is required")
	}

	uploadToken, err := repository.GetUploadToken(ctx, source, input)
	if err != nil {
		return Reference{}, withUploadStage(err, UploadStageGetUploadToken, "failed to acquire upload token")
	}
	binary, err := repository.UploadBytes(ctx, uploadToken, input)
	if err != nil {
		return Reference{}, withUploadStage(err, UploadStageUploadBytes, "failed to upload file bytes")
	}
	file, err := repository.CompleteUpload(ctx, source, binary)
	if err != nil {
		return Reference{}, withUploadStage(err, UploadStageFinalizeUpload, "failed to finalize uploaded file")
	}
	return file, nil
}

func resolveUploadSourceForWorkspace(ctx context.Context, service SessionResolutionService, workspaceID string) (SessionSource, *output.SessionSource, error) {
	source, err := service.ResolveUploadSourceForWorkspace(ctx, workspaceID)
	if err != nil {
		var appErr *coreerrors.Error
		if coreerrors.As(err, &appErr) {
			if appErr.Details == nil {
				appErr.Details = map[string]any{}
			}
			appErr.Details["uploadStage"] = string(UploadStageResolveSession)
			return SessionSource{}, nil, appErr
		}
		return SessionSource{}, nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialMissing, coreerrors.StageAuth, "compatible local session for file upload is required"),
			map[string]any{"uploadStage": string(UploadStageResolveSession)},
		)
	}
	return source, &output.SessionSource{Kind: source.Kind, StoreType: source.StoreType}, nil
}

func withUploadStage(err error, stage UploadStage, message string) error {
	if err == nil {
		return nil
	}

	var appErr *coreerrors.Error
	if coreerrors.As(err, &appErr) {
		if appErr.Stage == coreerrors.StageRemote {
			appErr.Stage = coreerrors.StageUpload
		}
		if appErr.Details == nil {
			appErr.Details = map[string]any{}
		}
		appErr.Details["uploadStage"] = string(stage)
		if appErr.Message == "" {
			appErr.Message = message
		}
		return appErr
	}

	return coreerrors.WithDetails(
		coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageUpload, message, err),
		map[string]any{"uploadStage": string(stage)},
	)
}

func validateUploadText(text string, emptyMessage string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, emptyMessage)
	}
	return text, nil
}
