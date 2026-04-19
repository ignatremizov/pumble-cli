package addonapi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/messaging"
)

// FetchMessage returns one visible message by explicit ID and channel selector.
func (client *Client) FetchMessage(ctx context.Context, selector messaging.ChannelSelector, messageID string) (messaging.SourceMessage, error) {
	query := url.Values{}
	query.Set("messageId", strings.TrimSpace(messageID))
	if channelID := strings.TrimSpace(selector.ChannelID); channelID != "" {
		query.Set("channelId", channelID)
	}
	if channelName := strings.TrimSpace(selector.ChannelName); channelName != "" {
		query.Set("channel", channelName)
	}

	request, err := client.NewRequest(ctx, http.MethodGet, "/fetchMessage", query, nil)
	if err != nil {
		return messaging.SourceMessage{}, err
	}

	var response messaging.SourceMessage
	if err := client.DoJSON(request, &response); err != nil {
		return messaging.SourceMessage{}, err
	}
	return response, nil
}

// FetchThreadReplies returns visible replies for one explicit thread root and channel selector.
func (client *Client) FetchThreadReplies(ctx context.Context, selector messaging.ChannelSelector, rootMessageID string, limit int) ([]messaging.SourceMessage, error) {
	query := url.Values{}
	query.Set("rootMessageId", strings.TrimSpace(rootMessageID))
	if channelID := strings.TrimSpace(selector.ChannelID); channelID != "" {
		query.Set("channelId", channelID)
	}
	if channelName := strings.TrimSpace(selector.ChannelName); channelName != "" {
		query.Set("channel", channelName)
	}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}

	request, err := client.NewRequest(ctx, http.MethodGet, "/fetchThreadReplies", query, nil)
	if err != nil {
		return nil, err
	}

	var response []messaging.SourceMessage
	if err := client.DoJSON(request, &response); err != nil {
		return nil, err
	}
	return response, nil
}
