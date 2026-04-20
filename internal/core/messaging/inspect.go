package messaging

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// SourceMessage is the flexible addon payload shape used by message inspection.
type SourceMessage struct {
	ID              string           `json:"id"`
	ChannelID       string           `json:"channelId,omitempty"`
	Author          string           `json:"author,omitempty"`
	Text            string           `json:"text,omitempty"`
	Timestamp       string           `json:"timestamp,omitempty"`
	TimestampMilli  int64            `json:"timestampMilli,omitempty"`
	Reactions       []map[string]any `json:"reactions,omitempty"`
	Files           []map[string]any `json:"files,omitempty"`
	Attachments     []map[string]any `json:"attachments,omitempty"`
	ThreadRootInfo  map[string]any   `json:"threadRootInfo,omitempty"`
	ThreadReplyInfo map[string]any   `json:"threadReplyInfo,omitempty"`
	ReplyCount      *int             `json:"replyCount,omitempty"`
}

// ShapeInspectedMessage converts one addon payload into the shared inspected-message model.
func ShapeInspectedMessage(message SourceMessage, channel ChannelContext, authorDisplay string) InspectedMessage {
	replyCount := message.ReplyCount
	if replyCount == nil {
		if repliesCount, ok := mapIntWithPresence(message.ThreadRootInfo, "repliesCount"); ok {
			replyCount = ptrInt(repliesCount)
		}
	}

	ref := targeting.MessageReference{
		MessageID:        strings.TrimSpace(message.ID),
		ConversationKind: "channel",
		ChannelID:        firstNonEmpty(strings.TrimSpace(channel.ChannelID), strings.TrimSpace(message.ChannelID)),
		ChannelName:      strings.TrimSpace(channel.ChannelName),
		AuthorUserID:     strings.TrimSpace(message.Author),
		SentAt:           parseMessageTime(message.Timestamp, message.TimestampMilli),
	}
	if threadRootID := firstNonEmpty(mapString(message.ThreadReplyInfo, "threadRootId"), mapString(message.ThreadReplyInfo, "threadRootMessageId")); threadRootID != "" {
		ref.ConversationKind = "thread_reply"
		ref.ThreadRootMessageID = threadRootID
	}

	return InspectedMessage{
		Ref:           ref,
		Text:          message.Text,
		AuthorDisplay: firstNonEmpty(strings.TrimSpace(authorDisplay), strings.TrimSpace(message.Author)),
		Reactions:     shapeReactions(message.Reactions),
		Files:         files.InspectVisibleReferences(message.Files, message.Attachments),
		FilesExposed:  message.Files != nil || message.Attachments != nil,
		IsThreadRoot:  len(message.ThreadRootInfo) > 0 || replyCount != nil,
		ReplyCount:    replyCount,
	}
}

// RenderInspectedMessage renders one inspected message snapshot for human-readable output.
func RenderInspectedMessage(w io.Writer, message InspectedMessage) error {
	if _, err := fmt.Fprintf(
		w,
		"- message=%s channelId=%s channelName=%s author=%s sentAt=%s\n",
		sanitizeHumanLine(message.Ref.MessageID),
		sanitizeHumanLine(message.Ref.ChannelID),
		sanitizeHumanLine(message.Ref.ChannelName),
		sanitizeHumanLine(firstNonEmpty(message.AuthorDisplay, message.Ref.AuthorUserID)),
		renderTime(message.Ref.SentAt),
	); err != nil {
		return err
	}
	if err := renderMultilineField(w, "text", message.Text); err != nil {
		return err
	}
	if message.Ref.ConversationKind == "thread_reply" && strings.TrimSpace(message.Ref.ThreadRootMessageID) != "" {
		if _, err := fmt.Fprintf(w, "  thread: reply to message=%s\n", sanitizeHumanLine(message.Ref.ThreadRootMessageID)); err != nil {
			return err
		}
	} else if message.IsThreadRoot {
		if message.ReplyCount != nil {
			if _, err := fmt.Fprintf(w, "  thread: root replies=%d\n", *message.ReplyCount); err != nil {
				return err
			}
		} else if _, err := fmt.Fprintln(w, "  thread: root"); err != nil {
			return err
		}
	}
	if len(message.Reactions) > 0 {
		if _, err := fmt.Fprintln(w, "  reactions:"); err != nil {
			return err
		}
		for _, reaction := range message.Reactions {
			if reaction.ActorHasReacted == nil {
				if _, err := fmt.Fprintf(w, "  - %s x%d\n", sanitizeHumanLine(reaction.Emoji), reaction.Count); err != nil {
					return err
				}
				continue
			}
			if _, err := fmt.Fprintf(w, "  - %s x%d actorHasReacted=%t\n", sanitizeHumanLine(reaction.Emoji), reaction.Count, *reaction.ActorHasReacted); err != nil {
				return err
			}
		}
	}
	if len(message.Files) > 0 {
		if _, err := fmt.Fprintln(w, "  files:"); err != nil {
			return err
		}
		for index, file := range message.Files {
			if _, err := fmt.Fprintf(
				w,
				"  %d. %s [fileId=%s mimeType=%s locator=%s path=%s thumbnails=%s createdAt=%s updatedAt=%s]\n",
				index+1,
				sanitizeHumanLine(renderOptionalString(file.Name, "<unnamed>")),
				sanitizeHumanLine(renderOptionalString(file.FileID, "<none>")),
				sanitizeHumanLine(renderOptionalString(file.MIMEType, "<none>")),
				sanitizeHumanLine(renderOptionalString(file.LocatorState, "<unknown>")),
				sanitizeHumanLine(renderOptionalString(file.Path, "<none>")),
				renderThumbnails(file.Thumbnails),
				renderTime(file.CreatedAt),
				renderTime(file.UpdatedAt),
			); err != nil {
				return err
			}
		}
	}
	if message.FilesExposed && len(message.Files) == 0 {
		if _, err := fmt.Fprintln(w, "  files: []"); err != nil {
			return err
		}
	}
	return nil
}

func shapeReactions(rawReactions []map[string]any) []ReactionSummary {
	if len(rawReactions) == 0 {
		return nil
	}

	shaped := make([]ReactionSummary, 0, len(rawReactions))
	for _, rawReaction := range rawReactions {
		emoji := firstNonEmpty(
			mapString(rawReaction, "emoji"),
			mapString(rawReaction, "name"),
			mapString(rawReaction, "value"),
		)
		if emoji == "" {
			continue
		}

		summary := ReactionSummary{
			Emoji: emoji,
			Count: mapInt(rawReaction, "count"),
		}
		if actorHasReacted, ok := mapBoolPtr(rawReaction, "actorHasReacted"); ok {
			summary.ActorHasReacted = actorHasReacted
		} else if reactedByMe, ok := mapBoolPtr(rawReaction, "reactedByMe"); ok {
			summary.ActorHasReacted = reactedByMe
		} else if active, ok := mapBoolPtr(rawReaction, "active"); ok {
			summary.ActorHasReacted = active
		}
		shaped = append(shaped, summary)
	}
	return shaped
}

func parseMessageTime(timestamp string, timestampMilli int64) *time.Time {
	timestamp = strings.TrimSpace(timestamp)
	if timestamp != "" {
		if parsed, err := time.Parse(time.RFC3339, timestamp); err == nil {
			value := parsed.UTC()
			return &value
		}
	}
	if timestampMilli > 0 {
		value := time.UnixMilli(timestampMilli).UTC()
		return &value
	}
	return nil
}

func renderTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return "<unknown>"
	}
	return value.UTC().Format(time.RFC3339)
}

func renderOptionalString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func renderThumbnails(thumbnails []string) string {
	if len(thumbnails) == 0 {
		return "<none>"
	}
	rendered := make([]string, 0, len(thumbnails))
	for _, thumbnail := range thumbnails {
		rendered = append(rendered, sanitizeHumanLine(thumbnail))
	}
	return strings.Join(rendered, ",")
}

func renderMultilineField(w io.Writer, label string, value string) error {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	if len(lines) == 0 {
		lines = []string{""}
	}
	if _, err := fmt.Fprintf(w, "  %s: %s\n", sanitizeHumanLine(label), sanitizeHumanMultilineLine(lines[0])); err != nil {
		return err
	}
	for _, line := range lines[1:] {
		if _, err := fmt.Fprintf(w, "    %s\n", sanitizeHumanMultilineLine(line)); err != nil {
			return err
		}
	}
	return nil
}

func sanitizeHumanLine(value string) string {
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

func sanitizeHumanMultilineLine(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		switch {
		case r == '\r' || r == '\t':
			builder.WriteByte(' ')
		case r < 0x20 || r == 0x7f:
			builder.WriteByte(' ')
		default:
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func mapString(source map[string]any, key string) string {
	if source == nil {
		return ""
	}
	value, ok := source[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case fmt.Stringer:
		return strings.TrimSpace(typed.String())
	case float64:
		return strconv.FormatInt(int64(typed), 10)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return ""
	}
}

func mapInt(source map[string]any, key string) int {
	if source == nil {
		return 0
	}
	value, ok := source[key]
	if !ok || value == nil {
		return 0
	}
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil {
			return parsed
		}
	}
	return 0
}

func mapIntWithPresence(source map[string]any, key string) (int, bool) {
	if source == nil {
		return 0, false
	}
	value, ok := source[key]
	if !ok || value == nil {
		return 0, false
	}
	switch typed := value.(type) {
	case float64:
		return int(typed), true
	case int:
		return typed, true
	case int64:
		return int(typed), true
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil {
			return parsed, true
		}
	}
	return 0, false
}

func mapBoolPtr(source map[string]any, key string) (*bool, bool) {
	if source == nil {
		return nil, false
	}
	value, ok := source[key]
	if !ok || value == nil {
		return nil, false
	}
	switch typed := value.(type) {
	case bool:
		return &typed, true
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(typed))
		if err == nil {
			return &parsed, true
		}
	}
	return nil, false
}

func ptrInt(value int) *int {
	return &value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
