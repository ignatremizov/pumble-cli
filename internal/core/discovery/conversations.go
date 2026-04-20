package discovery

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ConversationKind identifies one visible conversation type.
type ConversationKind string

const (
	// ConversationKindChannel identifies a channel.
	ConversationKindChannel ConversationKind = "channel"
	// ConversationKindDM identifies a one-to-one direct message.
	ConversationKindDM ConversationKind = "dm"
	// ConversationKindDMGroup identifies a multi-user direct message.
	ConversationKindDMGroup ConversationKind = "dm_group"
	// ConversationKindAll keeps list and lookup filters open to every visible conversation kind.
	ConversationKindAll ConversationKind = "all"
)

// Conversation is one visible conversation candidate.
type Conversation struct {
	Kind           ConversationKind           `json:"kind"`
	ConversationID string                     `json:"conversationId,omitempty"`
	WorkspaceID    string                     `json:"workspaceId,omitempty"`
	ChannelID      string                     `json:"channelId,omitempty"`
	ChannelName    string                     `json:"channelName,omitempty"`
	DisplayLabel   string                     `json:"displayLabel,omitempty"`
	Participants   []targeting.ParticipantRef `json:"participants,omitempty"`
	ParticipantIDs []string                   `json:"participantIds,omitempty"`
	IsArchived     bool                       `json:"isArchived,omitempty"`
}

// CanonicalChannelSelector returns the channel selector usable for channel-only upstream calls.
func (conversation Conversation) CanonicalChannelSelector() (channelID, channelName string) {
	return strings.TrimSpace(conversation.ChannelID), strings.TrimSpace(conversation.ChannelName)
}

// ConversationRepository lists visible conversations from the active addon context.
type ConversationRepository interface {
	ListConversations(ctx context.Context) ([]Conversation, error)
	GetChannel(ctx context.Context, channelID, channelName string) (Conversation, error)
}

// ConversationListRequest captures conversation-list filters.
type ConversationListRequest struct {
	Kind  ConversationKind
	Query string
}

// ConversationListResult is the list-conversations output.
type ConversationListResult struct {
	Kind            ConversationKind `json:"kind"`
	Query           string           `json:"query,omitempty"`
	Conversations   []Conversation   `json:"conversations"`
	VisibilityScope string           `json:"visibilityScope"`
}

// RenderHuman renders one conversation-list result.
func (result ConversationListResult) RenderHuman(w io.Writer) error {
	if _, err := fmt.Fprintln(w, "Conversations:"); err != nil {
		return err
	}
	for _, conversation := range result.Conversations {
		if _, err := fmt.Fprintf(
			w,
			"- %s [%s id=%s]\n",
			conversation.DisplayLabel,
			conversation.Kind,
			firstNonEmpty(conversation.ConversationID, conversation.ChannelID),
		); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "Visibility scope: %s\n", result.VisibilityScope)
	return err
}

// ConversationLookupRequest captures one conversation-lookup query.
type ConversationLookupRequest struct {
	Kind  ConversationKind
	Query string
}

// ConversationLookupResult is the conversation-lookup output.
type ConversationLookupResult struct {
	Kind            ConversationKind            `json:"kind"`
	Query           string                      `json:"query"`
	Status          targeting.ResolutionStatus  `json:"status"`
	Resolution      *targeting.ResolutionResult `json:"resolution,omitempty"`
	Selected        *Conversation               `json:"selected,omitempty"`
	Matches         []Conversation              `json:"matches,omitempty"`
	VisibilityScope string                      `json:"visibilityScope"`
}

// RenderHuman renders one conversation-lookup result.
func (result ConversationLookupResult) RenderHuman(w io.Writer) error {
	switch result.Status {
	case targeting.StatusResolved:
		if result.Selected != nil {
			if _, err := fmt.Fprintf(
				w,
				"Resolved conversation: %s [%s id=%s]\n",
				result.Selected.DisplayLabel,
				result.Selected.Kind,
				firstNonEmpty(result.Selected.ConversationID, result.Selected.ChannelID),
			); err != nil {
				return err
			}
		}
	case targeting.StatusAmbiguous:
		if _, err := fmt.Fprintf(w, "Multiple visible conversations matched %q:\n", result.Query); err != nil {
			return err
		}
		for _, conversation := range result.Matches {
			if _, err := fmt.Fprintf(
				w,
				"- %s [%s id=%s]\n",
				conversation.DisplayLabel,
				conversation.Kind,
				firstNonEmpty(conversation.ConversationID, conversation.ChannelID),
			); err != nil {
				return err
			}
		}
	case targeting.StatusNotFound:
		if _, err := fmt.Fprintf(w, "No visible conversation matched %q\n", result.Query); err != nil {
			return err
		}
	default:
		if _, err := fmt.Fprintf(w, "Conversation lookup status: %s\n", result.Status); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "Visibility scope: %s\n", result.VisibilityScope)
	return err
}

// ConversationService lists and looks up visible conversations.
type ConversationService struct {
	Repository ConversationRepository
}

// ValidateConversationKind rejects invalid conversation-kind filters instead of widening behavior.
func ValidateConversationKind(kind ConversationKind) (ConversationKind, error) {
	switch kind {
	case "", ConversationKindAll:
		return ConversationKindAll, nil
	case ConversationKindChannel, ConversationKindDM, ConversationKindDMGroup:
		return kind, nil
	default:
		return "", coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "conversation kind is invalid"),
			map[string]any{
				"kind":    string(kind),
				"allowed": []string{string(ConversationKindChannel), string(ConversationKindDM), string(ConversationKindDMGroup), string(ConversationKindAll)},
			},
		)
	}
}

// ListConversations returns visible conversations filtered by kind and query.
func (service ConversationService) ListConversations(ctx context.Context, request ConversationListRequest) (ConversationListResult, error) {
	kind, err := ValidateConversationKind(request.Kind)
	if err != nil {
		return ConversationListResult{}, err
	}
	if service.Repository == nil {
		return ConversationListResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "conversation repository is required")
	}

	conversations, err := service.Repository.ListConversations(ctx)
	if err != nil {
		return ConversationListResult{}, err
	}

	query := strings.TrimSpace(request.Query)
	filtered := filterConversations(conversations, kind, query)
	slices.SortStableFunc(filtered, compareConversations)

	return ConversationListResult{
		Kind:            kind,
		Query:           query,
		Conversations:   filtered,
		VisibilityScope: visibleScopeLabel,
	}, nil
}

// LookupConversation narrows one query to one visible conversation or an ambiguity-safe result.
func (service ConversationService) LookupConversation(ctx context.Context, request ConversationLookupRequest) (ConversationLookupResult, error) {
	kind, err := ValidateConversationKind(request.Kind)
	if err != nil {
		return ConversationLookupResult{}, err
	}
	if service.Repository == nil {
		return ConversationLookupResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "conversation repository is required")
	}

	conversations, err := service.Repository.ListConversations(ctx)
	if err != nil {
		return ConversationLookupResult{}, err
	}

	query := strings.TrimSpace(request.Query)
	matches := lookupConversations(conversations, kind, query)
	slices.SortStableFunc(matches, compareConversations)

	result := ConversationLookupResult{
		Kind:            kind,
		Query:           query,
		Matches:         matches,
		VisibilityScope: visibleScopeLabel,
	}

	switch len(matches) {
	case 0:
		result.Status = targeting.StatusNotFound
	case 1:
		result.Status = targeting.StatusResolved
		result.Selected = &matches[0]
		result.Matches = nil
	default:
		result.Status = targeting.StatusAmbiguous
	}

	return result, nil
}
func filterConversations(conversations []Conversation, kind ConversationKind, query string) []Conversation {
	filtered := make([]Conversation, 0, len(conversations))
	for _, conversation := range conversations {
		if kind != ConversationKindAll && conversation.Kind != kind {
			continue
		}
		if query != "" && !conversationMatchesQuery(conversation, query) {
			continue
		}
		filtered = append(filtered, conversation)
	}
	return filtered
}

func lookupConversations(conversations []Conversation, kind ConversationKind, query string) []Conversation {
	if strings.TrimSpace(query) == "" {
		return nil
	}

	exact := make([]Conversation, 0, len(conversations))
	for _, conversation := range conversations {
		if kind != ConversationKindAll && conversation.Kind != kind {
			continue
		}
		if conversationMatchesExact(conversation, query) {
			exact = append(exact, conversation)
		}
	}
	if len(exact) > 0 {
		return exact
	}

	return filterConversations(conversations, kind, query)
}

func conversationMatchesQuery(conversation Conversation, query string) bool {
	needle := normalizeSearch(query)
	if needle == "" {
		return true
	}

	fields := []string{
		conversation.ConversationID,
		conversation.ChannelID,
		conversation.ChannelName,
		conversation.DisplayLabel,
	}
	if conversationSupportsParticipantMatching(conversation.Kind) {
		fields = append(fields, conversation.ParticipantIDs...)
		for _, participant := range conversation.Participants {
			fields = append(fields, participant.UserID, participant.Email, participant.DisplayName)
		}
	}

	for _, field := range fields {
		if strings.Contains(normalizeSearch(field), needle) {
			return true
		}
	}
	return false
}

func conversationMatchesExact(conversation Conversation, query string) bool {
	needle := normalizeSearch(query)
	if needle == "" {
		return false
	}

	fields := []string{
		conversation.ConversationID,
		conversation.ChannelID,
		conversation.ChannelName,
		conversation.DisplayLabel,
	}
	for _, field := range fields {
		if normalizeSearch(field) == needle {
			return true
		}
	}
	if conversationSupportsParticipantMatching(conversation.Kind) {
		for _, participantID := range conversation.ParticipantIDs {
			if normalizeSearch(participantID) == needle {
				return true
			}
		}
		for _, participant := range conversation.Participants {
			participantFields := []string{participant.UserID, participant.Email, participant.DisplayName}
			for _, field := range participantFields {
				if normalizeSearch(field) == needle {
					return true
				}
			}
		}
	}
	return false
}

func conversationSupportsParticipantMatching(kind ConversationKind) bool {
	return kind == ConversationKindDM || kind == ConversationKindDMGroup
}

func compareConversations(left, right Conversation) int {
	if cmp := strings.Compare(string(left.Kind), string(right.Kind)); cmp != 0 {
		return cmp
	}
	if cmp := strings.Compare(normalizeSearch(left.DisplayLabel), normalizeSearch(right.DisplayLabel)); cmp != 0 {
		return cmp
	}
	return strings.Compare(firstNonEmpty(left.ConversationID, left.ChannelID), firstNonEmpty(right.ConversationID, right.ChannelID))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
