package addonapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type listConversationEnvelope struct {
	Channel     conversationPayload `json:"channel"`
	Users       []string            `json:"users"`
	WorkspaceID string              `json:"workspaceId"`
}

type conversationPayload struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ChannelType string `json:"channelType"`
	IsArchived  bool   `json:"isArchived"`
	WorkspaceID string `json:"workspaceId"`
}

type getChannelResponse struct {
	Channel     conversationPayload `json:"channel"`
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	WorkspaceID string              `json:"workspaceId"`
}

// ListConversations returns visible channels, direct messages, and DM groups.
func (client *Client) ListConversations(ctx context.Context) ([]discovery.Conversation, error) {
	request, err := client.NewRequest(ctx, http.MethodGet, "/listChannels", nil, nil)
	if err != nil {
		return nil, err
	}

	var response []listConversationEnvelope
	if err := client.DoJSON(request, &response); err != nil {
		return nil, err
	}

	usersByID, err := client.listUsersByID(ctx)
	if err != nil {
		if ctx != nil && (ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
			return nil, err
		}
		usersByID = nil
	}

	conversations := make([]discovery.Conversation, 0, len(response))
	for _, rawConversation := range response {
		payload := rawConversation.Channel
		if payload.WorkspaceID == "" && rawConversation.WorkspaceID != "" {
			payload.WorkspaceID = rawConversation.WorkspaceID
		}
		conversations = append(conversations, shapeConversation(payload, rawConversation.Users, usersByID))
	}
	return conversations, nil
}

func (client *Client) listUsersByID(ctx context.Context) (map[string]discovery.User, error) {
	users, err := client.ListUsers(ctx)
	if err != nil {
		return nil, err
	}

	usersByID := make(map[string]discovery.User, len(users))
	for _, user := range users {
		if strings.TrimSpace(user.ID) == "" {
			continue
		}
		usersByID[user.ID] = user
	}
	return usersByID, nil
}

// GetChannel resolves one visible channel by exact ID or name.
func (client *Client) GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error) {
	query := url.Values{}
	if strings.TrimSpace(channelID) != "" {
		query.Set("channelId", strings.TrimSpace(channelID))
	}
	if strings.TrimSpace(channelName) != "" {
		query.Set("channel", strings.TrimSpace(channelName))
	}

	request, err := client.NewRequest(ctx, http.MethodGet, "/getChannel", query, nil)
	if err != nil {
		return discovery.Conversation{}, err
	}

	var response getChannelResponse
	if err := client.DoJSON(request, &response); err != nil {
		return discovery.Conversation{}, err
	}

	payload := response.Channel
	if payload.ID == "" && response.ID != "" {
		payload.ID = response.ID
	}
	if payload.Name == "" && response.Name != "" {
		payload.Name = response.Name
	}
	if payload.WorkspaceID == "" && response.WorkspaceID != "" {
		payload.WorkspaceID = response.WorkspaceID
	}

	conversation := shapeConversation(payload, nil, nil)
	if conversation.Kind == discovery.ConversationKindAll {
		conversation.Kind = discovery.ConversationKindChannel
	}
	return conversation, nil
}

func shapeConversation(payload conversationPayload, participantIDs []string, usersByID map[string]discovery.User) discovery.Conversation {
	kind := mapConversationKind(payload.ChannelType, participantIDs)

	conversation := discovery.Conversation{
		Kind:           kind,
		ConversationID: payload.ID,
		WorkspaceID:    strings.TrimSpace(payload.WorkspaceID),
		IsArchived:     payload.IsArchived,
	}
	if kind == discovery.ConversationKindChannel {
		conversation.ChannelID = payload.ID
		conversation.ChannelName = payload.Name
	} else {
		conversation.ParticipantIDs = append([]string(nil), participantIDs...)
	}

	if kind == discovery.ConversationKindDM || kind == discovery.ConversationKindDMGroup {
		for _, participantID := range participantIDs {
			participant := targeting.ParticipantRef{UserID: participantID}
			if user, ok := usersByID[participantID]; ok {
				participant.Email = user.Email
				participant.DisplayName = user.Name
			}
			conversation.Participants = append(conversation.Participants, participant)
		}
	}

	switch kind {
	case discovery.ConversationKindChannel:
		conversation.DisplayLabel = "#" + firstNonEmpty(payload.Name, payload.ID)
	case discovery.ConversationKindDM:
		conversation.DisplayLabel = "DM " + dmParticipantLabel(conversation.Participants, participantIDs)
	case discovery.ConversationKindDMGroup:
		conversation.DisplayLabel = "DM group " + dmParticipantLabel(conversation.Participants, participantIDs)
	default:
		conversation.DisplayLabel = firstNonEmpty(payload.Name, payload.ID)
	}

	return conversation
}

func mapConversationKind(channelType string, participantIDs []string) discovery.ConversationKind {
	switch strings.ToUpper(strings.TrimSpace(channelType)) {
	case "DIRECT":
		if len(participantIDs) > 2 {
			return discovery.ConversationKindDMGroup
		}
		return discovery.ConversationKindDM
	case "GROUP_DIRECT", "GROUP_DM", "MULTI_DIRECT":
		return discovery.ConversationKindDMGroup
	default:
		return discovery.ConversationKindChannel
	}
}

func dmParticipantLabel(participants []targeting.ParticipantRef, participantIDs []string) string {
	labels := make([]string, 0, len(participants))
	for _, participant := range participants {
		switch {
		case strings.TrimSpace(participant.DisplayName) != "" && strings.TrimSpace(participant.Email) != "":
			labels = append(labels, participant.DisplayName+" <"+participant.Email+">")
		case strings.TrimSpace(participant.DisplayName) != "":
			labels = append(labels, participant.DisplayName)
		case strings.TrimSpace(participant.Email) != "":
			labels = append(labels, participant.Email)
		case strings.TrimSpace(participant.UserID) != "":
			labels = append(labels, participant.UserID)
		}
	}
	if len(labels) > 0 {
		return "(" + strings.Join(labels, ", ") + ")"
	}
	if len(participantIDs) == 0 {
		return "(visible participants unavailable)"
	}
	return "(" + strings.Join(participantIDs, ", ") + ")"
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
