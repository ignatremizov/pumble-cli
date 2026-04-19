package files

import (
	"context"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ChannelUploadTargetResolver resolves alias-backed channel targets before visible lookup.
type ChannelUploadTargetResolver interface {
	ResolveTargetInput(ctx context.Context, input string) (targeting.ResolutionResult, error)
}

// ChannelMessageUploadRepository performs shared upload stages plus the channel final-send step.
type ChannelMessageUploadRepository interface {
	SharedUploadRepository
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	ListConversations(ctx context.Context) ([]discovery.Conversation, error)
	SendChannelUploadedMessage(ctx context.Context, source SessionSource, channelID, channelName, text string, file Reference) (targeting.MessageReference, error)
}

// ChannelMessageUploadRequest captures one channel-message upload request.
type ChannelMessageUploadRequest struct {
	FilePath    string `json:"filePath"`
	Text        string `json:"text"`
	ChannelID   string `json:"channelId,omitempty"`
	ChannelName string `json:"channelName,omitempty"`
	Target      string `json:"target,omitempty"`
}

// ChannelMessageUploadService validates one local file, resolves the target channel, uploads the file, and sends the message.
type ChannelMessageUploadService struct {
	Repository      ChannelMessageUploadRepository
	SessionResolver SessionResolutionService
	Targets         ChannelUploadTargetResolver
}

// Upload executes one channel-message upload flow.
func (service ChannelMessageUploadService) Upload(ctx context.Context, request ChannelMessageUploadRequest) (UploadResult, *output.SessionSource, error) {
	localFile, err := ValidateLocalInput(request.FilePath)
	if err != nil {
		return UploadResult{}, nil, err
	}
	text, err := validateUploadText(request.Text, "channel message text is required")
	if err != nil {
		return UploadResult{}, nil, err
	}

	source, sessionSource, err := resolveUploadSource(ctx, service.SessionResolver)
	if err != nil {
		return UploadResult{}, nil, err
	}

	channel, err := service.resolveChannel(ctx, request)
	if err != nil {
		return UploadResult{}, sessionSource, withUploadStage(err, UploadStageResolveTarget, "failed to resolve upload target")
	}
	if err := ensureUploadWorkspaceMatches(source, channel.WorkspaceID, "channel target"); err != nil {
		return UploadResult{}, sessionSource, withUploadStage(err, UploadStageResolveTarget, "failed to resolve upload target")
	}

	file, err := executeSharedUpload(ctx, service.Repository, source, localFile)
	if err != nil {
		return UploadResult{}, sessionSource, err
	}

	messageRef, err := service.Repository.SendChannelUploadedMessage(
		ctx,
		source,
		strings.TrimSpace(channel.ChannelID),
		strings.TrimSpace(channel.ChannelName),
		text,
		file,
	)
	if err != nil {
		return UploadResult{}, sessionSource, withUploadStage(err, UploadStageSendChannelMessage, "failed to send uploaded channel message")
	}

	return UploadResult{
		TargetKind: UploadTargetChannelMessage,
		LocalFile:  localFile,
		File:       file,
		Message:    messageRef,
	}, sessionSource, nil
}

func ensureUploadWorkspaceMatches(source SessionSource, targetWorkspaceID, targetKind string) error {
	targetWorkspaceID = strings.TrimSpace(targetWorkspaceID)
	if targetWorkspaceID == "" {
		return nil
	}
	sourceWorkspaceID := strings.TrimSpace(source.WorkspaceID)
	if sourceWorkspaceID == "" || sourceWorkspaceID == targetWorkspaceID {
		return nil
	}
	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageAuth, "resolved target belongs to a different workspace than the active local session"),
		map[string]any{
			"sessionWorkspaceId": sourceWorkspaceID,
			"targetWorkspaceId":  targetWorkspaceID,
			"targetKind":         targetKind,
		},
	)
}

func (service ChannelMessageUploadService) resolveChannel(ctx context.Context, request ChannelMessageUploadRequest) (discovery.Conversation, error) {
	if service.Repository == nil {
		return discovery.Conversation{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "channel upload repository is required")
	}

	target := strings.TrimSpace(request.Target)
	channelID := strings.TrimSpace(request.ChannelID)
	channelName := strings.TrimSpace(request.ChannelName)
	hasTarget := target != ""
	hasSelector := channelID != "" || channelName != ""
	if hasTarget && hasSelector {
		return discovery.Conversation{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide exactly one of --target, --channel-id, or --channel-name")
	}
	if !hasTarget && !hasSelector {
		return discovery.Conversation{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required"),
			map[string]any{"selectors": []string{"target", "channelId", "channelName"}},
		)
	}
	if channelID != "" && channelName != "" {
		return discovery.Conversation{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --channel-id or --channel-name")
	}

	query := target
	if hasTarget {
		var resolveErr error
		query, resolveErr = resolveChannelTargetInput(ctx, service.Targets, target)
		if resolveErr != nil {
			return discovery.Conversation{}, resolveErr
		}
	}
	if !hasTarget {
		channel, err := service.Repository.GetChannel(ctx, channelID, channelName)
		if err != nil {
			var appErr *coreerrors.Error
			if coreerrors.As(err, &appErr) && (appErr.Code != coreerrors.CodeRemoteFailure && appErr.Code != coreerrors.CodeCredentialMissing && appErr.Code != coreerrors.CodeCredentialStorage) {
				return discovery.Conversation{}, coreerrors.WithDetails(
					coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid", err),
					map[string]any{"input": firstNonEmpty(channelID, channelName)},
				)
			}
			return discovery.Conversation{}, err
		}
		return channel, nil
	}

	if service.Targets != nil {
		if resolution, err := service.Targets.ResolveTargetInput(ctx, query); err == nil && resolution.Status == targeting.StatusResolved && resolution.Selected.Kind == targeting.TargetChannel {
			channel, getErr := service.Repository.GetChannel(ctx, resolution.Selected.ChannelID, resolution.Selected.ChannelName)
			if getErr != nil {
				return discovery.Conversation{}, getErr
			}
			return channel, nil
		}
	}

	result, err := (discovery.ConversationService{Repository: channelConversationRepository{repository: service.Repository}}).LookupConversation(ctx, discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindChannel,
		Query: query,
	})
	if err != nil {
		return discovery.Conversation{}, err
	}
	switch result.Status {
	case targeting.StatusResolved:
		if result.Selected == nil {
			return discovery.Conversation{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "channel lookup resolved without a selected channel")
		}
		return *result.Selected, nil
	case targeting.StatusAmbiguous:
		return discovery.Conversation{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "channel target is ambiguous"),
			map[string]any{"input": query, "matches": result.Matches},
		)
	default:
		return discovery.Conversation{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
			map[string]any{"input": query},
		)
	}
}

func resolveChannelTargetInput(ctx context.Context, resolver ChannelUploadTargetResolver, input string) (string, error) {
	parsed := targeting.Parser{}.ParseTarget(input)
	if parsed.Status == targeting.StatusResolved && parsed.Selected.Kind == targeting.TargetChannel {
		return firstNonEmpty(parsed.Selected.ChannelID, parsed.Selected.ChannelName), nil
	}
	if resolver == nil {
		return input, nil
	}
	resolution, err := resolver.ResolveTargetInput(ctx, input)
	if err != nil {
		return "", err
	}
	switch resolution.Status {
	case targeting.StatusResolved:
		if resolution.Selected.Kind != targeting.TargetChannel {
			return "", coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel upload requires a channel target"),
				map[string]any{"input": input, "resolvedKind": string(resolution.Selected.Kind)},
			)
		}
		query := firstNonEmpty(resolution.Selected.ChannelID, resolution.Selected.ChannelName)
		if query == "" {
			return "", coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel target is missing a canonical selector"),
				map[string]any{"input": input},
			)
		}
		return query, nil
	case targeting.StatusAmbiguous:
		return "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "channel target is ambiguous"),
			map[string]any{"input": input, "matches": resolution.Matches},
		)
	case targeting.StatusInvalid:
		return "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
			map[string]any{"input": input},
		)
	default:
		return input, nil
	}
}

type channelConversationRepository struct {
	repository ChannelMessageUploadRepository
}

func (repository channelConversationRepository) ListConversations(ctx context.Context) ([]discovery.Conversation, error) {
	return repository.repository.ListConversations(ctx)
}

func (repository channelConversationRepository) GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error) {
	return repository.repository.GetChannel(ctx, channelID, channelName)
}
