package files

import (
	"context"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ThreadReplyUploadRepository performs shared upload stages plus the inferred thread-reply final-send step.
type ThreadReplyUploadRepository interface {
	SharedUploadRepository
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
		return UploadResult{}, nil, err
	}
	text, err := validateUploadText(request.Text, "reply text is required")
	if err != nil {
		return UploadResult{}, nil, err
	}

	source, sessionSource, err := resolveUploadSource(ctx, service.SessionResolver)
	if err != nil {
		return UploadResult{}, nil, err
	}

	messageRef, err := resolveExplicitThreadReplyTarget(request.MessageID, request.ChannelID, request.ChannelName)
	if err != nil {
		return UploadResult{}, sessionSource, err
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

func resolveExplicitThreadReplyTarget(messageID, channelID, channelName string) (targeting.MessageReference, error) {
	channelID = strings.TrimSpace(channelID)
	channelName = strings.TrimSpace(channelName)
	if channelID == "" && channelName == "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required")
	}
	if channelID != "" && channelName != "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --channel-id or --channel-name")
	}

	resolution := targeting.Parser{}.ParseMessageReference(messageID, channelID, channelName)
	if resolution.Status != targeting.StatusResolved || resolution.MessageRef == nil {
		return targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{"messageId": strings.TrimSpace(messageID), "channelId": channelID, "channel": channelName},
		)
	}
	return *resolution.MessageRef, nil
}
