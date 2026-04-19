package threads

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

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
}

// RenderHuman renders one thread view with explicit root and ordered replies.
func (view View) RenderHuman(w io.Writer) error {
	channelLabel := view.Root.Ref.ChannelName
	if channelLabel == "" {
		channelLabel = view.Root.Ref.ChannelID
	}
	if _, err := fmt.Fprintf(w, "Thread for message=%s channel=%s:\n", view.Root.Ref.MessageID, channelLabel); err != nil {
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
	for _, reply := range view.Replies {
		if err := messaging.RenderInspectedMessage(w, reply); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "Visibility scope: %s\n", view.VisibilityScope)
	return err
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
	messageID := strings.TrimSpace(request.MessageID)
	if messageID == "" {
		return View{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "thread root message ID is required")
	}
	if service.Repository == nil {
		return View{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "thread repository is required")
	}

	channel, err := service.Repository.GetChannel(ctx, request.Channel.ChannelID, request.Channel.ChannelName)
	if err != nil {
		return View{}, err
	}
	resolvedSelector, err := resolveChannelSelector(channel)
	if err != nil {
		return View{}, err
	}

	root, err := service.Repository.FetchMessage(ctx, resolvedSelector, messageID)
	if err != nil {
		return View{}, err
	}
	replies, err := service.Repository.FetchThreadReplies(ctx, resolvedSelector, messageID, request.Limit)
	if err != nil {
		return View{}, err
	}

	authorDisplays := service.authorDisplayIndex(ctx)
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
		replyView := messaging.ShapeInspectedMessage(reply, channelContext, authorDisplays[reply.Author])
		replyView.Ref.ConversationKind = "thread_reply"
		replyView.Ref.ThreadRootMessageID = rootView.Ref.MessageID
		replyViews = append(replyViews, replyView)
	}
	slices.SortStableFunc(replyViews, compareMessages)

	return View{
		Root:            rootView,
		Replies:         replyViews,
		VisibilityScope: visibleRepliesOnly,
	}, nil
}

func (service Service) authorDisplayIndex(ctx context.Context) map[string]string {
	if service.Users == nil {
		return map[string]string{}
	}

	users, err := service.Users.ListUsers(ctx)
	if err != nil {
		return map[string]string{}
	}

	index := make(map[string]string, len(users))
	for _, user := range users {
		if user.ID == "" {
			continue
		}
		index[user.ID] = user.DisplayLabel()
	}
	return index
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
	if channelName := strings.TrimSpace(channel.ChannelName); channelName != "" {
		return messaging.ChannelSelector{ChannelName: channelName}, nil
	}
	return messaging.ChannelSelector{}, coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "resolved channel is missing a canonical selector"),
		map[string]any{
			"kind":           string(channel.Kind),
			"conversationId": strings.TrimSpace(channel.ConversationID),
		},
	)
}

func compareMessages(left, right messaging.InspectedMessage) int {
	leftTime := messageTime(left.Ref.SentAt)
	rightTime := messageTime(right.Ref.SentAt)
	if leftTime.Before(rightTime) {
		return -1
	}
	if leftTime.After(rightTime) {
		return 1
	}
	return strings.Compare(left.Ref.MessageID, right.Ref.MessageID)
}

func messageTime(value *time.Time) time.Time {
	if value == nil || value.IsZero() {
		return time.Unix(0, 0).UTC()
	}
	return value.UTC()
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
