package addonapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// AddReaction adds one reaction to one explicit message reference.
func (client *Client) AddReaction(ctx context.Context, messageRef targeting.MessageReference, emoji string) error {
	if strings.TrimSpace(messageRef.ChannelID) == "" && strings.TrimSpace(messageRef.ChannelName) == "" {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction target is missing channel context")
	}
	body := map[string]any{
		"messageId": strings.TrimSpace(messageRef.MessageID),
		"reaction":  strings.TrimSpace(emoji),
	}
	if channelID := strings.TrimSpace(messageRef.ChannelID); channelID != "" {
		body["channelId"] = channelID
	} else if channelName := strings.TrimSpace(messageRef.ChannelName); channelName != "" {
		body["channel"] = channelName
	}
	request, err := client.NewRequest(ctx, http.MethodPost, "/addReaction", nil, body)
	if err != nil {
		return err
	}
	return client.DoJSON(request, nil)
}

// RemoveReaction removes one reaction from one explicit message reference.
func (client *Client) RemoveReaction(ctx context.Context, messageRef targeting.MessageReference, emoji string) error {
	if strings.TrimSpace(messageRef.ChannelID) == "" && strings.TrimSpace(messageRef.ChannelName) == "" {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction target is missing channel context")
	}
	query := url.Values{}
	query.Set("messageId", strings.TrimSpace(messageRef.MessageID))
	query.Set("reaction", strings.TrimSpace(emoji))
	if channelID := strings.TrimSpace(messageRef.ChannelID); channelID != "" {
		query.Set("channelId", channelID)
	} else if channelName := strings.TrimSpace(messageRef.ChannelName); channelName != "" {
		query.Set("channel", channelName)
	}

	request, err := client.NewRequest(ctx, http.MethodDelete, "/removeReaction", query, nil)
	if err != nil {
		return err
	}
	return client.DoJSON(request, nil)
}
