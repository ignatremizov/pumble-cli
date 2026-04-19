package addonapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// EnsureVisibleMessage verifies that one message reference is still visible through the addon API.
func (client *Client) EnsureVisibleMessage(ctx context.Context, messageRef targeting.MessageReference) error {
	selector := messaging.ChannelSelector{ChannelName: strings.TrimSpace(messageRef.ChannelName)}
	if channelID := strings.TrimSpace(messageRef.ChannelID); channelID != "" {
		selector = messaging.ChannelSelector{ChannelID: channelID}
	}
	_, err := client.FetchMessage(ctx, selector, strings.TrimSpace(messageRef.MessageID))
	return err
}

// AddReaction adds one reaction to one explicit message reference.
func (client *Client) AddReaction(ctx context.Context, messageRef targeting.MessageReference, emoji string) error {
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
