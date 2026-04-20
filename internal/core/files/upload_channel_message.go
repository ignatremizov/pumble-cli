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
		return UploadResult{}, nil, withUploadStage(err, UploadStageValidateLocal, "failed to validate local upload input")
	}
	text, err := validateUploadText(request.Text)
	if err != nil {
		return UploadResult{}, nil, withUploadStage(err, UploadStageValidateLocal, "failed to validate local upload input")
	}

	channel, err := service.resolveChannel(ctx, request)
	if err != nil {
		return UploadResult{}, nil, withUploadStage(err, UploadStageResolveTarget, "failed to resolve upload target")
	}
	workspaceID := strings.TrimSpace(channel.WorkspaceID)
	if workspaceID == "" {
		return UploadResult{}, nil, withUploadStage(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel upload requires a channel workspace visible to the current addon credentials"),
			UploadStageResolveTarget,
			"failed to resolve upload target",
		)
	}
	source, sessionSource, err := resolveUploadSourceForWorkspace(ctx, service.SessionResolver, workspaceID)
	if err != nil {
		return UploadResult{}, nil, err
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
		return discovery.Conversation{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide exactly one of --channel-target, --channel-id, or --channel-name")
	}
	if !hasTarget && !hasSelector {
		return discovery.Conversation{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required"),
			map[string]any{"selectors": []string{"channelTarget", "channelId", "channelName"}},
		)
	}
	if channelID != "" && channelName != "" {
		return discovery.Conversation{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --channel-id or --channel-name")
	}

	if hasTarget {
		resolution, resolveErr := resolveChannelTargetInput(ctx, service.Targets, target)
		if resolveErr != nil {
			return discovery.Conversation{}, resolveErr
		}
		switch resolution.Status {
		case targeting.StatusResolved:
			if resolution.Selected.Kind != targeting.TargetChannel {
				return discovery.Conversation{}, coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel upload requires a channel target"),
					map[string]any{"input": target, "resolvedKind": string(resolution.Selected.Kind)},
				)
			}
			channelID, channelName := resolution.Selected.ChannelID, resolution.Selected.ChannelName
			if strings.TrimSpace(channelID) != "" {
				channelName = ""
			}
			channel, err := service.Repository.GetChannel(ctx, channelID, channelName)
			if err != nil {
				return discovery.Conversation{}, mapExactChannelLookupError(err, target)
			}
			if err := ensureExactChannelUploadSelector(channelID, channelName, channel); err != nil {
				return discovery.Conversation{}, err
			}
			return channel, nil
		case targeting.StatusAmbiguous:
			return discovery.Conversation{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "channel target is ambiguous"),
				map[string]any{"input": target, "matches": resolution.Matches},
			)
		case targeting.StatusInvalid:
			return discovery.Conversation{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
				map[string]any{"input": target},
			)
		}
		result, err := (discovery.ConversationService{Repository: channelConversationRepository{repository: service.Repository}}).LookupConversation(ctx, discovery.ConversationLookupRequest{
			Kind:  discovery.ConversationKindChannel,
			Query: target,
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
				map[string]any{"input": target, "matches": result.Matches},
			)
		default:
			return discovery.Conversation{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
				map[string]any{"input": target},
			)
		}
	}
	if !hasTarget {
		channel, err := service.Repository.GetChannel(ctx, channelID, channelName)
		if err != nil {
			return discovery.Conversation{}, mapExactChannelLookupError(err, firstNonEmpty(channelID, channelName))
		}
		if err := ensureExactChannelUploadSelector(channelID, channelName, channel); err != nil {
			return discovery.Conversation{}, err
		}
		return channel, nil
	}
	return discovery.Conversation{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid")
}

func mapExactChannelLookupError(err error, input string) error {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr == nil {
		return err
	}
	if appErr.Code != coreerrors.CodeRemoteFailure {
		return err
	}
	if status, ok := appErr.Details["status"].(float64); ok && int(status) == 404 {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
			map[string]any{"input": strings.TrimSpace(input)},
		)
	}
	if status, ok := appErr.Details["status"].(int); ok && status == 404 {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
			map[string]any{"input": strings.TrimSpace(input)},
		)
	}
	return err
}

func resolveChannelTargetInput(ctx context.Context, resolver ChannelUploadTargetResolver, input string) (targeting.ResolutionResult, error) {
	parsed := targeting.Parser{}.ParseTarget(input)
	if parsed.Status == targeting.StatusResolved && parsed.Selected.Kind == targeting.TargetChannel {
		return parsed, nil
	}
	if resolver == nil {
		return targeting.ResolutionResult{
			Input:            input,
			InputKind:        "target",
			SelectedInput:    input,
			ResolutionSource: targeting.SourceLookup,
		}, nil
	}
	resolution, err := resolver.ResolveTargetInput(ctx, input)
	if err != nil {
		return targeting.ResolutionResult{}, err
	}
	return resolution, nil
}

func ensureExactChannelUploadSelector(channelID, channelName string, channel discovery.Conversation) error {
	if channel.Kind != discovery.ConversationKindChannel {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
			map[string]any{"channelId": strings.TrimSpace(channelID), "channel": strings.TrimSpace(channelName), "kind": string(channel.Kind)},
		)
	}
	if strings.TrimSpace(channelID) != "" && strings.TrimSpace(channel.ChannelID) != strings.TrimSpace(channelID) {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
			map[string]any{"input": strings.TrimSpace(channelID)},
		)
	}
	if strings.TrimSpace(channelName) != "" && strings.TrimSpace(channel.ChannelName) != strings.TrimSpace(channelName) {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
			map[string]any{"input": strings.TrimSpace(channelName)},
		)
	}
	return nil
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
