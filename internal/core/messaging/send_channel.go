package messaging

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ChannelTargetInputResolver resolves canonical or alias-backed target inputs before visible-channel lookup.
type ChannelTargetInputResolver interface {
	ResolveTargetInput(ctx context.Context, input string) (targeting.ResolutionResult, error)
}

// SendChannelRepository resolves visible channels and performs live channel sends.
type SendChannelRepository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	ListConversations(ctx context.Context) ([]discovery.Conversation, error)
	SendChannelMessage(ctx context.Context, selector ChannelSelector, text string) (SourceMessage, error)
}

// SendChannelRequest captures one channel-send request.
type SendChannelRequest struct {
	Target  string
	Channel ChannelSelector
	Text    string
	Preview bool
}

// SendChannelResult reports one previewed or live channel-send outcome.
type SendChannelResult struct {
	Preview    bool                        `json:"preview"`
	Resolution targeting.ResolutionResult  `json:"resolution"`
	Target     targeting.ResolvedTarget    `json:"target"`
	Text       string                      `json:"text"`
	Message    *targeting.MessageReference `json:"message,omitempty"`
}

// RenderHuman renders one channel-send preview or success result.
func (result SendChannelResult) RenderHuman(w io.Writer) error {
	modeLabel := mutationActionLabel(result.Preview, "Sent")

	channelLabel := result.Target.ChannelName
	if channelLabel == "" {
		channelLabel = result.Target.ChannelID
	}

	if _, err := fmt.Fprintf(w, "%s channel message to %s\n", modeLabel, sanitizeHumanLine(channelLabel)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(
		w,
		"Channel: id=%s name=%s source=%s input=%s\n",
		sanitizeHumanLine(renderOptionalString(result.Target.ChannelID, "<none>")),
		sanitizeHumanLine(renderOptionalString(result.Target.ChannelName, "<none>")),
		sanitizeHumanLine(string(result.Resolution.ResolutionSource)),
		sanitizeHumanLine(renderOptionalString(result.Resolution.Input, "<none>")),
	); err != nil {
		return err
	}
	if err := renderMultilineField(w, "text", result.Text); err != nil {
		return err
	}
	if result.Preview {
		_, err := fmt.Fprintln(w, "No remote mutation performed.")
		return err
	}
	if result.Message == nil {
		return nil
	}
	_, err := fmt.Fprintf(
		w,
		"Message: id=%s channelId=%s channelName=%s\n",
		sanitizeHumanLine(result.Message.MessageID),
		sanitizeHumanLine(result.Message.ChannelID),
		sanitizeHumanLine(result.Message.ChannelName),
	)
	return err
}

// SendChannelService resolves one channel target and previews or sends one channel message.
type SendChannelService struct {
	Repository SendChannelRepository
	Targets    ChannelTargetInputResolver
}

// Send executes one preview or live channel-send request.
func (service SendChannelService) Send(ctx context.Context, request SendChannelRequest) (SendChannelResult, error) {
	if service.Repository == nil {
		return SendChannelResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "channel send repository is required")
	}

	text, err := PrepareAuthoredText(request.Text, "channel message text is required")
	if err != nil {
		return SendChannelResult{}, err
	}

	resolution, lookupQuery, err := service.resolveInput(ctx, request)
	if err != nil {
		return SendChannelResult{}, err
	}

	channel, err := service.resolveVisibleChannel(ctx, resolution, lookupQuery)
	if err != nil {
		return SendChannelResult{}, err
	}

	target := targeting.ResolvedTarget{
		Kind:           targeting.TargetChannel,
		ChannelID:      strings.TrimSpace(channel.ChannelID),
		ChannelName:    strings.TrimSpace(channel.ChannelName),
		ConversationID: strings.TrimSpace(channel.ConversationID),
		DisplayLabel:   strings.TrimSpace(channel.DisplayLabel),
	}
	resolution.Status = targeting.StatusResolved
	resolution.Selected = target
	resolution.SelectedInput = firstNonEmpty(target.ChannelID, target.ChannelName, resolution.SelectedInput)

	result := SendChannelResult{
		Preview:    request.Preview,
		Resolution: resolution,
		Target:     target,
		Text:       text,
	}
	if request.Preview {
		return result, nil
	}
	if strings.TrimSpace(target.ChannelID) == "" {
		return SendChannelResult{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel is missing a stable channel ID")
	}

	sentMessage, err := service.Repository.SendChannelMessage(ctx, canonicalResolvedChannelSelector(channel), text)
	if err != nil {
		return SendChannelResult{}, err
	}

	messageID := strings.TrimSpace(sentMessage.ID)
	if messageID == "" {
		return SendChannelResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "channel send response omitted message id"),
			map[string]any{"channelId": target.ChannelID},
		)
	}
	sentChannelID := strings.TrimSpace(sentMessage.ChannelID)
	if sentChannelID == "" {
		return SendChannelResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "sent message is missing channel context"),
			map[string]any{"channelId": target.ChannelID, "messageId": messageID},
		)
	}
	if sentChannelID != target.ChannelID {
		return SendChannelResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "sent message belongs to a different channel than the selected channel"),
			map[string]any{"channelId": target.ChannelID, "fetchedChannelId": sentChannelID, "messageId": messageID},
		)
	}
	result.Message = &targeting.MessageReference{
		MessageID:        messageID,
		ConversationKind: "channel",
		ChannelID:        firstNonEmpty(sentChannelID, target.ChannelID),
		ChannelName:      target.ChannelName,
	}

	return result, nil
}

func (service SendChannelService) resolveInput(ctx context.Context, request SendChannelRequest) (targeting.ResolutionResult, string, error) {
	target := strings.TrimSpace(request.Target)
	selector := request.Channel
	hasTarget := target != ""
	hasSelector := selector.CanonicalValue() != ""

	switch {
	case hasTarget && hasSelector:
		return targeting.ResolutionResult{}, "", coreerrors.New(
			coreerrors.CodeCLIInvalid,
			coreerrors.StageConfig,
			"provide exactly one of --target, --channel-id, or --channel-name",
		)
	case !hasTarget && !hasSelector:
		return targeting.ResolutionResult{}, "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required"),
			map[string]any{"selectors": []string{"target", "channelId", "channelName"}},
		)
	}

	if hasSelector {
		if err := selector.Validate(); err != nil {
			return targeting.ResolutionResult{}, "", err
		}

		inputKind := "channelName"
		if strings.TrimSpace(selector.ChannelID) != "" {
			inputKind = "channelId"
		}

		query := selector.CanonicalValue()
		return targeting.ResolutionResult{
			Input:            query,
			InputKind:        inputKind,
			SelectedInput:    query,
			ResolutionSource: targeting.SourceLookup,
		}, query, nil
	}

	parsed := targeting.Parser{}.ParseTarget(target)
	if parsed.Status == targeting.StatusResolved {
		if parsed.Selected.Kind != targeting.TargetChannel {
			return targeting.ResolutionResult{}, "", coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel send requires a channel target"),
				map[string]any{
					"input":        target,
					"resolvedKind": string(parsed.Selected.Kind),
				},
			)
		}
		query := firstNonEmpty(parsed.Selected.ChannelID, parsed.Selected.ChannelName)
		if query == "" {
			return targeting.ResolutionResult{}, "", coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel target is missing a canonical selector"),
				map[string]any{"input": target},
			)
		}
		return parsed, query, nil
	}

	if service.Targets != nil {
		resolution, err := service.Targets.ResolveTargetInput(ctx, target)
		if err != nil {
			return targeting.ResolutionResult{}, "", err
		}

		switch resolution.Status {
		case targeting.StatusResolved:
			if resolution.Selected.Kind != targeting.TargetChannel {
				return targeting.ResolutionResult{}, "", coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel send requires a channel target"),
					map[string]any{
						"input":        target,
						"resolvedKind": string(resolution.Selected.Kind),
					},
				)
			}

			query := firstNonEmpty(resolution.Selected.ChannelID, resolution.Selected.ChannelName)
			if query == "" {
				return targeting.ResolutionResult{}, "", coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel target is missing a canonical selector"),
					map[string]any{"input": target},
				)
			}
			return resolution, query, nil
		case targeting.StatusAmbiguous:
			return targeting.ResolutionResult{}, "", coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "channel target is ambiguous"),
				map[string]any{
					"input":   target,
					"matches": resolution.Matches,
				},
			)
		case targeting.StatusInvalid:
			return targeting.ResolutionResult{}, "", coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
				map[string]any{"input": target},
			)
		}
	}

	return targeting.ResolutionResult{
		Input:            target,
		InputKind:        "target",
		SelectedInput:    target,
		ResolutionSource: targeting.SourceLookup,
	}, target, nil
}

func (service SendChannelService) resolveVisibleChannel(ctx context.Context, resolution targeting.ResolutionResult, query string) (discovery.Conversation, error) {
	normalizedResolution := normalizeChannelResolution(resolution)
	if (resolution.InputKind == "channelId" || resolution.InputKind == "channelName") ||
		(resolution.Status == targeting.StatusResolved && resolution.Selected.Kind == targeting.TargetChannel) {
		channelID := firstIf(resolution.InputKind == "channelId", resolution.Input)
		channelName := firstIf(resolution.InputKind == "channelName", resolution.Input)
		if normalizedResolution.Status == targeting.StatusResolved && normalizedResolution.Selected.Kind == targeting.TargetChannel {
			channelID, channelName = canonicalChannelLookupSelector(normalizedResolution.Selected)
		}
		channel, err := service.Repository.GetChannel(
			ctx,
			channelID,
			channelName,
		)
		if err != nil {
			return discovery.Conversation{}, mapExactSendChannelLookupError(err, firstNonEmpty(channelID, channelName))
		}
		if channel.Kind != discovery.ConversationKindChannel {
			return discovery.Conversation{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel send requires a resolved channel"),
				map[string]any{
					"kind":           string(channel.Kind),
					"conversationId": strings.TrimSpace(channel.ConversationID),
				},
			)
		}
		if err := ensureResolutionMatchesSelector(normalizedResolution, channel); err != nil {
			return discovery.Conversation{}, err
		}
		return channel, nil
	}

	lookupResult, err := discovery.ConversationService{Repository: sendChannelConversationRepository{repository: service.Repository}}.LookupConversation(ctx, discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindChannel,
		Query: query,
	})
	if err != nil {
		return discovery.Conversation{}, err
	}

	switch lookupResult.Status {
	case targeting.StatusResolved:
		if lookupResult.Selected == nil {
			return discovery.Conversation{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "channel lookup resolved without a selected channel"),
				map[string]any{"query": query},
			)
		}

		channel := *lookupResult.Selected
		if channel.Kind != discovery.ConversationKindChannel {
			return discovery.Conversation{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel send requires a resolved channel"),
				map[string]any{
					"query":          query,
					"kind":           string(channel.Kind),
					"conversationId": strings.TrimSpace(channel.ConversationID),
				},
			)
		}
		if canonicalResolvedChannelSelector(channel).CanonicalValue() == "" {
			return discovery.Conversation{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel is missing a canonical selector"),
				map[string]any{
					"query":          query,
					"conversationId": strings.TrimSpace(channel.ConversationID),
				},
			)
		}
		if err := ensureResolutionMatchesSelector(normalizedResolution, channel); err != nil {
			return discovery.Conversation{}, err
		}
		return channel, nil
	case targeting.StatusAmbiguous:
		return discovery.Conversation{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "channel target is ambiguous"),
			map[string]any{
				"query":   query,
				"matches": lookupResult.Matches,
			},
		)
	case targeting.StatusNotFound:
		return discovery.Conversation{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is not visible or does not exist"),
			map[string]any{
				"query":  query,
				"status": string(lookupResult.Status),
			},
		)
	default:
		return discovery.Conversation{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target could not be resolved"),
			map[string]any{
				"query":  query,
				"status": string(lookupResult.Status),
			},
		)
	}
}

func mapExactSendChannelLookupError(err error, input string) error {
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

func firstIf(ok bool, value string) string {
	if ok {
		return value
	}
	return ""
}

func canonicalChannelLookupSelector(target targeting.ResolvedTarget) (string, string) {
	channelID := strings.TrimSpace(target.ChannelID)
	if channelID != "" {
		return channelID, ""
	}
	return "", strings.TrimSpace(target.ChannelName)
}

func normalizeChannelResolution(resolution targeting.ResolutionResult) targeting.ResolutionResult {
	if resolution.Status != targeting.StatusResolved || resolution.Selected.Kind != targeting.TargetChannel {
		return resolution
	}
	if strings.TrimSpace(resolution.Selected.ChannelID) == "" {
		return resolution
	}
	normalized := resolution
	normalized.Selected.ChannelName = ""
	return normalized
}

func ensureResolutionMatchesSelector(resolution targeting.ResolutionResult, channel discovery.Conversation) error {
	if resolution.Status == targeting.StatusResolved && resolution.Selected.Kind == targeting.TargetChannel {
		if selectedID := strings.TrimSpace(resolution.Selected.ChannelID); selectedID != "" && strings.TrimSpace(channel.ChannelID) != selectedID {
			return coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
				map[string]any{"input": resolution.Input, "channelId": selectedID},
			)
		}
		if selectedName := strings.TrimSpace(resolution.Selected.ChannelName); selectedName != "" && strings.TrimSpace(channel.ChannelName) != selectedName {
			return coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
				map[string]any{"input": resolution.Input, "channel": selectedName},
			)
		}
	}
	switch resolution.InputKind {
	case "channelId":
		if input := strings.TrimSpace(resolution.Input); input != "" && strings.TrimSpace(channel.ChannelID) != input {
			return coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
				map[string]any{"input": input, "inputKind": resolution.InputKind},
			)
		}
	case "channelName":
		if input := strings.TrimSpace(resolution.Input); input != "" && strings.TrimSpace(channel.ChannelName) != input {
			return coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
				map[string]any{"input": input, "inputKind": resolution.InputKind},
			)
		}
	}
	return nil
}

type sendChannelConversationRepository struct {
	repository SendChannelRepository
}

func (repository sendChannelConversationRepository) ListConversations(ctx context.Context) ([]discovery.Conversation, error) {
	return repository.repository.ListConversations(ctx)
}

func (repository sendChannelConversationRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	return discovery.Conversation{}, nil
}
