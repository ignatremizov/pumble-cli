package files

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// DownloadRequest captures one visible-file download request.
type DownloadRequest struct {
	ChannelID   string `json:"channelId,omitempty"`
	ChannelName string `json:"channelName,omitempty"`
	MessageID   string `json:"messageId"`
	FileID      string `json:"fileId,omitempty"`
	FileName    string `json:"fileName,omitempty"`
	FileIndex   int    `json:"fileIndex,omitempty"`
	OutputPath  string `json:"outputPath"`
}

// DownloadResult reports one successful file download.
type DownloadResult struct {
	Message     targeting.MessageReference `json:"message"`
	File        Reference                  `json:"file"`
	SavedTo     string                     `json:"savedTo"`
	SessionKind string                     `json:"-"`
	StoreType   string                     `json:"-"`
}

// RenderHuman renders one download result.
func (result DownloadResult) RenderHuman(w io.Writer) error {
	_, err := fmt.Fprintf(
		w,
		"Downloaded %s [fileId=%s] from message=%s to %s\n",
		renderOptional(result.File.Name, "<unnamed>"),
		renderOptional(result.File.FileID, "<none>"),
		result.Message.MessageID,
		result.SavedTo,
	)
	return err
}

// DownloadRepository resolves one visible channel and fetches one message with file metadata.
type DownloadRepository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	FetchMessage(ctx context.Context, channelID, channelName, messageID string) (SourceMessageSnapshot, error)
}

// FileDownloader retrieves file-host URLs to local disk.
type FileDownloader interface {
	Download(ctx context.Context, fileURL string, sessionSource SessionSource, outputPath string) error
}

// SourceMessageSnapshot captures only the upstream message fields needed for file selection.
type SourceMessageSnapshot struct {
	ID                  string           `json:"id"`
	ChannelID           string           `json:"channelId,omitempty"`
	ThreadRootMessageID string           `json:"threadRootMessageId,omitempty"`
	Files               []map[string]any `json:"files,omitempty"`
	Attachments         []map[string]any `json:"attachments,omitempty"`
}

// DownloadService resolves visible file metadata and downloads one selected file.
type DownloadService struct {
	Repository      DownloadRepository
	SessionResolver SessionResolutionService
	Downloader      FileDownloader
}

// ValidateDownloadRequest performs the local-only file-download checks that do not require addon auth.
func ValidateDownloadRequest(request DownloadRequest) error {
	selector := channelSelector{ChannelID: request.ChannelID, ChannelName: request.ChannelName}
	if err := selector.validate(); err != nil {
		return err
	}
	if strings.TrimSpace(request.MessageID) == "" {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "file download requires an explicit channel message reference")
	}
	provided := 0
	if strings.TrimSpace(request.FileID) != "" {
		provided++
	}
	if strings.TrimSpace(request.FileName) != "" {
		provided++
	}
	if request.FileIndex > 0 {
		provided++
	}
	if provided != 1 {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide exactly one of --file-id, --file-name, or --file-index")
	}
	if _, err := validateDownloadDestination(request.OutputPath); err != nil {
		return err
	}
	return nil
}

// Download resolves and downloads one visible file.
func (service DownloadService) Download(ctx context.Context, request DownloadRequest) (DownloadResult, *output.SessionSource, error) {
	if service.Repository == nil {
		return DownloadResult{}, nil, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "download repository is required")
	}
	if service.Downloader == nil {
		return DownloadResult{}, nil, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "file downloader is required")
	}

	messageRef, selector, workspaceID, err := resolveMessageDownloadReference(ctx, service.Repository, request.MessageID, request.ChannelID, request.ChannelName)
	if err != nil {
		return DownloadResult{}, nil, err
	}
	rawMessage, err := service.Repository.FetchMessage(ctx, selector.ChannelID, selector.ChannelName, messageRef.MessageID)
	if err != nil {
		return DownloadResult{}, nil, err
	}
	fetchedMessageID := strings.TrimSpace(rawMessage.ID)
	switch {
	case fetchedMessageID == "":
		return DownloadResult{}, nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "fetched message is missing a message ID"),
			map[string]any{"requestedMessageId": messageRef.MessageID},
		)
	case fetchedMessageID != messageRef.MessageID:
		return DownloadResult{}, nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "fetched message id did not match the requested message"),
			map[string]any{"requestedMessageId": messageRef.MessageID, "fetchedMessageId": fetchedMessageID},
		)
	}
	if err := messagingEnsureMessageBelongsToChannel(rawMessage.ChannelID, selector.ChannelID, messageRef.MessageID); err != nil {
		return DownloadResult{}, nil, err
	}

	fileRef, err := selectVisibleFile(InspectVisibleReferences(rawMessage.Files, rawMessage.Attachments), request)
	if err != nil {
		return DownloadResult{}, nil, err
	}
	if strings.TrimSpace(fileRef.Path) == "" {
		return DownloadResult{}, nil, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "selected file does not expose a downloadable locator")
	}

	outputPath, err := validateDownloadDestination(request.OutputPath)
	if err != nil {
		return DownloadResult{}, nil, err
	}
	sessionSource, err := service.SessionResolver.ResolveDownloadSourceForURLAndWorkspace(ctx, fileRef.Path, workspaceID)
	if err != nil {
		return DownloadResult{}, nil, err
	}
	if !sessionSource.HasDownloadAuthForURL(fileRef.Path) {
		return DownloadResult{}, nil, coreerrors.New(coreerrors.CodeCredentialMissing, coreerrors.StageAuth, "compatible local session for file download is required")
	}

	if err := service.Downloader.Download(ctx, fileRef.Path, sessionSource, outputPath); err != nil {
		return DownloadResult{}, &output.SessionSource{Kind: sessionSource.Kind, StoreType: sessionSource.StoreType}, err
	}
	result := DownloadResult{
		Message:     messageRef,
		File:        fileRef,
		SavedTo:     outputPath,
		SessionKind: sessionSource.Kind,
		StoreType:   sessionSource.StoreType,
	}
	return result, &output.SessionSource{Kind: sessionSource.Kind, StoreType: sessionSource.StoreType}, nil
}

func messagingEnsureMessageBelongsToChannel(messageChannelID, channelID, messageID string) error {
	messageChannelID = strings.TrimSpace(messageChannelID)
	channelID = strings.TrimSpace(channelID)
	if channelID == "" {
		return nil
	}
	if messageChannelID == "" {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message is missing channel context"),
			map[string]any{"messageId": strings.TrimSpace(messageID), "channelId": channelID},
		)
	}
	if messageChannelID == channelID {
		return nil
	}
	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message belongs to a different channel than the selected channel"),
		map[string]any{"messageId": strings.TrimSpace(messageID), "fetchedChannelId": messageChannelID, "channelId": channelID},
	)
}

type channelSelector struct {
	ChannelID   string
	ChannelName string
}

func (selector channelSelector) validate() error {
	channelID := strings.TrimSpace(selector.ChannelID)
	channelName := strings.TrimSpace(selector.ChannelName)
	switch {
	case channelID == "" && channelName == "":
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required"),
			map[string]any{"selectors": []string{"channelId", "channelName"}},
		)
	case channelID != "" && channelName != "":
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --channel-id or --channel-name")
	default:
		return nil
	}
}

func resolveMessageDownloadReference(ctx context.Context, repository DownloadRepository, messageID string, channelID string, channelName string) (targeting.MessageReference, channelSelector, string, error) {
	selector := channelSelector{ChannelID: channelID, ChannelName: channelName}
	if err := selector.validate(); err != nil {
		return targeting.MessageReference{}, channelSelector{}, "", err
	}
	if repository == nil {
		return targeting.MessageReference{}, channelSelector{}, "", coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "download repository is required")
	}

	trimmedMessageID := strings.TrimSpace(messageID)
	if trimmedMessageID == "" {
		return targeting.MessageReference{}, channelSelector{}, "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "file download requires an explicit channel message reference")
	}

	channel, err := repository.GetChannel(ctx, selector.ChannelID, selector.ChannelName)
	if err != nil {
		return targeting.MessageReference{}, channelSelector{}, "", err
	}
	if err := ensureResolvedDownloadChannel(selector, channel); err != nil {
		return targeting.MessageReference{}, channelSelector{}, "", err
	}
	resolvedChannelID, resolvedChannelName := channel.CanonicalChannelSelector()
	resolution := targeting.Parser{}.ParseMessageReference(trimmedMessageID, resolvedChannelID, resolvedChannelName)
	if resolution.Status != targeting.StatusResolved || resolution.MessageRef == nil {
		return targeting.MessageReference{}, channelSelector{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "file download requires an explicit channel message reference"),
			map[string]any{
				"messageId": trimmedMessageID,
				"channelId": selector.ChannelID,
				"channel":   selector.ChannelName,
			},
		)
	}
	return *resolution.MessageRef, channelSelector{ChannelID: resolvedChannelID, ChannelName: resolvedChannelName}, strings.TrimSpace(channel.WorkspaceID), nil
}

func ensureResolvedDownloadChannel(selector channelSelector, channel discovery.Conversation) error {
	if channel.Kind != discovery.ConversationKindChannel {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "file download requires an explicit channel message reference"),
			map[string]any{"channelId": selector.ChannelID, "channel": selector.ChannelName, "kind": string(channel.Kind)},
		)
	}
	if strings.TrimSpace(selector.ChannelID) != "" && strings.TrimSpace(channel.ChannelID) != strings.TrimSpace(selector.ChannelID) {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "file download requires an explicit channel message reference"),
			map[string]any{"channelId": strings.TrimSpace(selector.ChannelID)},
		)
	}
	if strings.TrimSpace(selector.ChannelName) != "" && strings.TrimSpace(channel.ChannelName) != strings.TrimSpace(selector.ChannelName) {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "file download requires an explicit channel message reference"),
			map[string]any{"channel": strings.TrimSpace(selector.ChannelName)},
		)
	}
	return nil
}

func selectVisibleFile(files []Reference, request DownloadRequest) (Reference, error) {
	provided := 0
	if strings.TrimSpace(request.FileID) != "" {
		provided++
	}
	if strings.TrimSpace(request.FileName) != "" {
		provided++
	}
	if request.FileIndex > 0 {
		provided++
	}
	if provided != 1 {
		return Reference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide exactly one of --file-id, --file-name, or --file-index")
	}

	if request.FileIndex > 0 {
		index := request.FileIndex - 1
		if index < 0 || index >= len(files) {
			return Reference{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "file index is out of range"),
				map[string]any{"fileIndex": request.FileIndex, "visibleCount": len(files)},
			)
		}
		return files[index], nil
	}

	matches := make([]Reference, 0, 2)
	for _, file := range files {
		if request.FileID != "" && strings.TrimSpace(file.FileID) == strings.TrimSpace(request.FileID) {
			matches = append(matches, file)
			continue
		}
		if request.FileName != "" && strings.EqualFold(strings.TrimSpace(file.Name), strings.TrimSpace(request.FileName)) {
			matches = append(matches, file)
		}
	}
	switch len(matches) {
	case 0:
		return Reference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "no visible file matched the requested selector")
	case 1:
		return matches[0], nil
	default:
		return Reference{}, coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "file selector matched multiple visible files")
	}
}

func validateDownloadDestination(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS, "download output path is required")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to normalize download output path", err)
	}
	parent := filepath.Dir(absPath)
	info, err := os.Stat(parent)
	if err != nil || !info.IsDir() {
		return "", coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "download destination parent directory must exist")
	}
	if err := rejectSymlinkedAncestors(parent); err != nil {
		return "", err
	}
	if _, err := os.Stat(absPath); err == nil {
		return "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS, "download output path already exists")
	} else if !os.IsNotExist(err) {
		return "", coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to inspect download output path", err)
	}
	return absPath, nil
}

func rejectSymlinkedAncestors(path string) error {
	for current := filepath.Clean(path); ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to inspect download destination path", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "download destination must not use symlinked parent directories")
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
	}
}

func renderOptional(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}
