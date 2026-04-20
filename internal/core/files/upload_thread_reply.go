package files

import (
	"context"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ThreadReplyUploadRepository performs shared upload stages plus the inferred thread-reply final-send step.
type ThreadReplyUploadRepository interface {
	SharedUploadRepository
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	FetchMessage(ctx context.Context, channelID, channelName, messageID string) (SourceMessageSnapshot, error)
	SendThreadReplyUploadedMessage(ctx context.Context, source SessionSource, messageRef targeting.MessageReference, text string, file Reference) (targeting.MessageReference, error)
}

// ThreadReplyUploadRequest captures one thread-reply upload request.
type ThreadReplyUploadRequest struct {
	FilePath    string `json:"filePath"`
	Text        string `json:"text"`
	ChannelID   string `json:"channelId,omitempty"`
	ChannelName string `json:"channelName,omitempty"`
	MessageID   string `json:"messageId"`
}

// ThreadReplyUploadService validates one local file, validates the explicit reply target, uploads the file, and sends the reply.
type ThreadReplyUploadService struct {
	Repository      ThreadReplyUploadRepository
	SessionResolver SessionResolutionService
}

// Upload executes one thread-reply upload flow.
func (service ThreadReplyUploadService) Upload(ctx context.Context, request ThreadReplyUploadRequest) (UploadResult, *output.SessionSource, error) {
	localFile, err := ValidateLocalInput(request.FilePath)
	if err != nil {
		return UploadResult{}, nil, withUploadStage(err, UploadStageValidateLocal, "failed to validate local upload input")
	}
	text, err := validateUploadText(request.Text)
	if err != nil {
		return UploadResult{}, nil, withUploadStage(err, UploadStageValidateLocal, "failed to validate local upload input")
	}

	messageRef, targetWorkspaceID, err := resolveCanonicalThreadReplyTarget(ctx, service.Repository, request.MessageID, request.ChannelID, request.ChannelName)
	if err != nil {
		return UploadResult{}, nil, withUploadStage(classifyThreadReplyTargetError(err), UploadStageResolveTarget, "failed to resolve upload target")
	}
	if strings.TrimSpace(targetWorkspaceID) == "" {
		return UploadResult{}, nil, withUploadStage(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "thread-reply upload requires a channel workspace visible to the current addon credentials"),
			UploadStageResolveTarget,
			"failed to resolve upload target",
		)
	}
	source, sessionSource, err := resolveUploadSourceForWorkspace(ctx, service.SessionResolver, targetWorkspaceID)
	if err != nil {
		return UploadResult{}, nil, err
	}

	file, err := executeSharedUpload(ctx, service.Repository, source, localFile)
	if err != nil {
		return UploadResult{}, sessionSource, err
	}

	replyRef, err := service.Repository.SendThreadReplyUploadedMessage(ctx, source, messageRef, text, file)
	if err != nil {
		return UploadResult{}, sessionSource, withUploadStage(err, UploadStageSendThreadReply, "failed to send uploaded thread reply")
	}

	return UploadResult{
		TargetKind: UploadTargetThreadReply,
		LocalFile:  localFile,
		File:       file,
		Message:    replyRef,
	}, sessionSource, nil
}

func classifyThreadReplyTargetError(err error) error {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr == nil {
		return err
	}
	status, _ := appErr.Details["status"].(int)
	if appErr.Stage == coreerrors.StageRemote && status == 404 {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			appErr.Details,
		)
	}
	return err
}

func resolveCanonicalThreadReplyTarget(
	ctx context.Context,
	repository ThreadReplyUploadRepository,
	messageID, channelID, channelName string,
) (targeting.MessageReference, string, error) {
	channelID = strings.TrimSpace(channelID)
	channelName = strings.TrimSpace(channelName)
	switch {
	case channelID == "" && channelName == "":
		return targeting.MessageReference{}, "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required")
	case channelID != "" && channelName != "":
		return targeting.MessageReference{}, "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --channel-id or --channel-name")
	}
	if repository == nil {
		return targeting.MessageReference{}, "", coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "thread upload repository is required")
	}
	trimmedMessageID := strings.TrimSpace(messageID)
	if trimmedMessageID == "" {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{"messageId": "", "channelId": strings.TrimSpace(channelID), "channel": strings.TrimSpace(channelName)},
		)
	}
	channel, err := repository.GetChannel(ctx, channelID, channelName)
	if err != nil {
		return targeting.MessageReference{}, "", err
	}
	resolvedChannelID := strings.TrimSpace(channel.ChannelID)
	resolvedChannelName := strings.TrimSpace(channel.ChannelName)
	if resolvedChannelID == "" && resolvedChannelName == "" {
		return targeting.MessageReference{}, "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel is missing a canonical selector")
	}
	if channel.Kind != discovery.ConversationKindChannel {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{"messageId": trimmedMessageID, "channelId": channelID, "channel": channelName, "kind": string(channel.Kind)},
		)
	}
	if channelID != "" && resolvedChannelID != channelID {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{"messageId": trimmedMessageID, "channelId": channelID, "channel": channelName},
		)
	}
	if channelName != "" && resolvedChannelName != channelName {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{"messageId": trimmedMessageID, "channelId": channelID, "channel": channelName},
		)
	}
	resolution := targeting.Parser{}.ParseMessageReference(trimmedMessageID, resolvedChannelID, resolvedChannelName)
	if resolution.Status != targeting.StatusResolved || resolution.MessageRef == nil {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{"messageId": trimmedMessageID, "channelId": resolvedChannelID, "channel": resolvedChannelName},
		)
	}
	messageRef := *resolution.MessageRef
	targetMessage, err := repository.FetchMessage(ctx, messageRef.ChannelID, messageRef.ChannelName, messageRef.MessageID)
	if err != nil {
		return targeting.MessageReference{}, "", err
	}
	fetchedMessageID := strings.TrimSpace(targetMessage.ID)
	if fetchedMessageID == "" {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message is missing a message ID"),
			map[string]any{"messageId": messageRef.MessageID},
		)
	}
	if fetchedMessageID != messageRef.MessageID {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message id did not match the requested message"),
			map[string]any{"messageId": messageRef.MessageID, "fetchedMessageId": fetchedMessageID},
		)
	}
	if strings.TrimSpace(targetMessage.ChannelID) == "" {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message is missing channel context"),
			map[string]any{"messageId": messageRef.MessageID, "channelId": messageRef.ChannelID},
		)
	}
	if strings.TrimSpace(targetMessage.ChannelID) != messageRef.ChannelID {
		return targeting.MessageReference{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message belongs to a different channel than the selected channel"),
			map[string]any{"messageId": messageRef.MessageID, "fetchedChannelId": strings.TrimSpace(targetMessage.ChannelID), "channelId": messageRef.ChannelID},
		)
	}
	if threadRootID := strings.TrimSpace(targetMessage.ThreadRootMessageID); threadRootID != "" {
		messageRef.ThreadRootMessageID = threadRootID
	}
	return messageRef, strings.TrimSpace(channel.WorkspaceID), nil
}
