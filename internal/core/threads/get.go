package threads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
)

const visibleRepliesOnly = "visible replies only"

// GetRequest captures one explicit thread inspection request.
type GetRequest struct {
	Channel   messaging.ChannelSelector `json:"channel"`
	MessageID string                    `json:"messageId"`
	Limit     int                       `json:"limit,omitempty"`
	// LimitProvided distinguishes an explicit zero from an omitted limit.
	LimitProvided bool `json:"-"`
}

// RenderHuman renders one thread view with explicit root and ordered replies.
func (view View) RenderHuman(w io.Writer) error {
	channelLabel := view.Root.Ref.ChannelName
	if channelLabel == "" {
		channelLabel = view.Root.Ref.ChannelID
	}
	if _, err := fmt.Fprintf(
		w,
		"Thread for message=%s channel=%s:\n",
		messagingSanitizeHumanLine(view.Root.Ref.MessageID),
		messagingSanitizeHumanLine(channelLabel),
	); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "Root:"); err != nil {
		return err
	}
	if err := messaging.RenderInspectedMessage(w, view.Root); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "Replies:"); err != nil {
		return err
	}
	if len(view.Replies) == 0 {
		if _, err := fmt.Fprintln(w, "  []"); err != nil {
			return err
		}
	} else {
		for _, reply := range view.Replies {
			if err := messaging.RenderInspectedMessage(w, reply); err != nil {
				return err
			}
		}
	}
	_, err := fmt.Fprintf(w, "Visibility scope: %s\n", messagingSanitizeHumanLine(view.VisibilityScope))
	return err
}

func messagingSanitizeHumanLine(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			builder.WriteByte(' ')
		case r < 0x20 || r == 0x7f:
			builder.WriteByte(' ')
		default:
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func mapString(values map[string]any, key string) string {
	if values == nil {
		return ""
	}
	raw, ok := values[key]
	if !ok {
		return ""
	}
	value, _ := raw.(string)
	return strings.TrimSpace(value)
}

// Repository resolves one channel and fetches thread root/replies.
type Repository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	FetchMessage(ctx context.Context, selector messaging.ChannelSelector, messageID string) (messaging.SourceMessage, error)
	FetchThreadReplies(ctx context.Context, selector messaging.ChannelSelector, rootMessageID string, limit int) ([]messaging.SourceMessage, error)
}

// UserDirectory resolves visible-user display metadata for message authors.
type UserDirectory interface {
	ListUsers(ctx context.Context) ([]discovery.User, error)
}

// Service inspects one explicit thread root and its visible replies.
type Service struct {
	Repository Repository
	Users      UserDirectory
}

// Get returns the root message and ordered visible replies for one thread.
func (service Service) Get(ctx context.Context, request GetRequest) (View, error) {
	if err := request.Channel.Validate(); err != nil {
		return View{}, err
	}
	if request.Limit < 0 || (request.Limit == 0 && request.LimitProvided) {
		return View{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "thread reply limit must be greater than zero")
	}
	messageID := strings.TrimSpace(request.MessageID)
	if messageID == "" {
		return View{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "thread root message ID is required")
	}
	if service.Repository == nil {
		return View{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "thread repository is required")
	}

	channel, err := service.Repository.GetChannel(ctx, request.Channel.ChannelID, request.Channel.ChannelName)
	if err != nil {
		return View{}, mapThreadChannelLookupError(err, request.Channel, messageID)
	}
	if err := ensureThreadChannelMatchesSelector(request.Channel, channel, messageID); err != nil {
		return View{}, err
	}
	resolvedSelector, err := resolveChannelSelector(channel)
	if err != nil {
		return View{}, err
	}

	root, err := service.Repository.FetchMessage(ctx, resolvedSelector, messageID)
	if err != nil {
		return View{}, messaging.MapMissingMessageReferenceError(err, messageID)
	}
	switch fetchedRootID := strings.TrimSpace(root.ID); {
	case fetchedRootID == "":
		return View{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched thread root is missing a message ID"),
			map[string]any{"requestedRootMessageId": messageID},
		)
	case fetchedRootID != messageID:
		return View{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched thread root does not match the requested message"),
			map[string]any{"requestedRootMessageId": messageID, "fetchedMessageId": fetchedRootID},
		)
	}
	if err := messaging.EnsureMessageBelongsToChannel(root.ChannelID, channel.ChannelID, messageID); err != nil {
		return View{}, err
	}
	if strings.TrimSpace(firstNonEmpty(mapString(root.ThreadReplyInfo, "threadRootId"), mapString(root.ThreadReplyInfo, "threadRootMessageId"))) != "" {
		return View{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "thread inspection requires a thread root message"),
			map[string]any{"messageId": messageID},
		)
	}
	inspectedRoot := messaging.ShapeInspectedMessage(root, messaging.ChannelContext{
		ChannelID:   firstNonEmpty(channel.ChannelID, request.Channel.ChannelID),
		ChannelName: firstNonEmpty(channel.ChannelName, request.Channel.ChannelName),
	}, "")
	if inspectedRoot.Ref.ConversationKind == "thread_reply" {
		return View{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "thread inspection requires a thread root message"),
			map[string]any{"messageId": inspectedRoot.Ref.MessageID, "threadRootMessageId": inspectedRoot.Ref.ThreadRootMessageID},
		)
	}
	replies, err := service.Repository.FetchThreadReplies(ctx, resolvedSelector, messageID, request.Limit)
	if err != nil {
		return View{}, err
	}

	authorDisplays, err := service.authorDisplayIndex(ctx)
	if err != nil {
		return View{}, err
	}
	channelContext := messaging.ChannelContext{
		ChannelID:   firstNonEmpty(channel.ChannelID, request.Channel.ChannelID),
		ChannelName: firstNonEmpty(channel.ChannelName, request.Channel.ChannelName),
	}

	rootView := messaging.ShapeInspectedMessage(root, channelContext, authorDisplays[root.Author])
	rootView.Ref.ConversationKind = "channel"
	rootView.Ref.ThreadRootMessageID = ""
	rootView.IsThreadRoot = true

	replyViews := make([]messaging.InspectedMessage, 0, len(replies))
	for _, reply := range replies {
		if strings.TrimSpace(reply.ID) == "" {
			return View{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "thread reply is missing a message ID"),
				map[string]any{"requestedRootMessageId": rootView.Ref.MessageID},
			)
		}
		if strings.TrimSpace(reply.ID) == rootView.Ref.MessageID {
			return View{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "thread replies payload included the thread root message"),
				map[string]any{"requestedRootMessageId": rootView.Ref.MessageID, "messageId": strings.TrimSpace(reply.ID)},
			)
		}
		if err := messaging.EnsureMessageBelongsToChannel(reply.ChannelID, channel.ChannelID, reply.ID); err != nil {
			return View{}, err
		}
		replyView := messaging.ShapeInspectedMessage(reply, channelContext, authorDisplays[reply.Author])
		replyRootID := strings.TrimSpace(replyView.Ref.ThreadRootMessageID)
		switch {
		case replyRootID == "":
			return View{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "thread reply is missing a thread root reference"),
				map[string]any{"messageId": replyView.Ref.MessageID},
			)
		case replyRootID != rootView.Ref.MessageID:
			return View{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "thread reply root does not match the requested thread"),
				map[string]any{"messageId": replyView.Ref.MessageID, "threadRootMessageId": replyRootID, "requestedRootMessageId": rootView.Ref.MessageID},
			)
		}
		replyView.Ref.ConversationKind = "thread_reply"
		replyView.IsThreadRoot = false
		replyView.ReplyCount = nil
		replyViews = append(replyViews, replyView)
	}

	return View{
		Root:            rootView,
		Replies:         replyViews,
		VisibilityScope: visibleRepliesOnly,
	}, nil
}

func (service Service) authorDisplayIndex(ctx context.Context) (map[string]string, error) {
	if service.Users == nil {
		return map[string]string{}, nil
	}

	users, err := service.Users.ListUsers(ctx)
	if err != nil {
		if ctx != nil && (ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
			return nil, err
		}
		return map[string]string{}, nil
	}

	index := make(map[string]string, len(users))
	for _, user := range users {
		if user.ID == "" {
			continue
		}
		index[user.ID] = user.DisplayLabel()
	}
	return index, nil
}

func resolveChannelSelector(channel discovery.Conversation) (messaging.ChannelSelector, error) {
	if channel.Kind != discovery.ConversationKindChannel {
		return messaging.ChannelSelector{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "thread inspection requires a resolved channel"),
			map[string]any{
				"kind":           string(channel.Kind),
				"conversationId": strings.TrimSpace(channel.ConversationID),
			},
		)
	}
	if channelID := strings.TrimSpace(channel.ChannelID); channelID != "" {
		return messaging.ChannelSelector{ChannelID: channelID}, nil
	}
	return messaging.ChannelSelector{}, coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel is missing a stable channel ID"),
		map[string]any{
			"kind":           string(channel.Kind),
			"conversationId": strings.TrimSpace(channel.ConversationID),
			"channel":        strings.TrimSpace(channel.ChannelName),
		},
	)
}

func ensureThreadChannelMatchesSelector(selector messaging.ChannelSelector, channel discovery.Conversation, messageID string) error {
	switch {
	case strings.TrimSpace(selector.ChannelID) != "" && strings.TrimSpace(channel.ChannelID) != strings.TrimSpace(selector.ChannelID):
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "thread inspection requires an explicit channel message reference"),
			map[string]any{"channelId": strings.TrimSpace(selector.ChannelID), "messageId": strings.TrimSpace(messageID)},
		)
	case strings.TrimSpace(selector.ChannelName) != "" && strings.TrimSpace(channel.ChannelName) != strings.TrimSpace(selector.ChannelName):
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "thread inspection requires an explicit channel message reference"),
			map[string]any{"channel": strings.TrimSpace(selector.ChannelName), "messageId": strings.TrimSpace(messageID)},
		)
	default:
		return nil
	}
}

func mapThreadChannelLookupError(err error, selector messaging.ChannelSelector, messageID string) error {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) || appErr == nil {
		return err
	}
	if appErr.Code != coreerrors.CodeRemoteFailure {
		return err
	}
	status := 0
	switch typed := appErr.Details["status"].(type) {
	case int:
		status = typed
	case float64:
		status = int(typed)
	}
	if status != 404 {
		return err
	}
	details := map[string]any{"messageId": strings.TrimSpace(messageID)}
	if channelID := strings.TrimSpace(selector.ChannelID); channelID != "" {
		details["channelId"] = channelID
	}
	if channelName := strings.TrimSpace(selector.ChannelName); channelName != "" {
		details["channel"] = channelName
	}
	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "thread inspection requires an explicit channel message reference"),
		details,
	)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}
