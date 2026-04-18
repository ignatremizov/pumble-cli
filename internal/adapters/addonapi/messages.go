package addonapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/messaging"
)

// ListChannelMessages returns visible messages from one selected channel.
func (client *Client) ListChannelMessages(ctx context.Context, selector messaging.ChannelSelector, limit int) ([]messaging.SourceMessage, error) {
	query := url.Values{}
	if channelID := strings.TrimSpace(selector.ChannelID); channelID != "" {
		query.Set("channelId", channelID)
	}
	if channelName := strings.TrimSpace(selector.ChannelName); channelName != "" {
		query.Set("channel", channelName)
	}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}

	request, err := client.NewRequest(ctx, http.MethodGet, "/listMessages", query, nil)
	if err != nil {
		return nil, err
	}

	var response json.RawMessage
	if err := client.DoJSON(request, &response); err != nil {
		return nil, err
	}
	return decodeListMessagesResponse(response)
}

// SearchChannelMessages returns visible scoped search results from one selected channel.
func (client *Client) SearchChannelMessages(ctx context.Context, selector messaging.ChannelSelector, queryText string) ([]messaging.SourceMessage, error) {
	searchBody := map[string]any{
		"text": queryText,
		"in":   []string{selector.CanonicalValue()},
	}

	request, err := client.NewRequest(ctx, http.MethodPost, "/searchMessages", nil, searchBody)
	if err != nil {
		return nil, err
	}

	var response []messaging.SourceMessage
	if err := client.DoJSON(request, &response); err != nil {
		return nil, err
	}
	return response, nil
}

type listMessagesEnvelope struct {
	Messages []messaging.SourceMessage `json:"messages"`
}

func decodeListMessagesResponse(raw json.RawMessage) ([]messaging.SourceMessage, error) {
	var envelope listMessagesEnvelope
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Messages != nil {
		return envelope.Messages, nil
	}

	var messages []messaging.SourceMessage
	if err := json.Unmarshal(raw, &messages); err != nil {
		return nil, err
	}
	return messages, nil
}
