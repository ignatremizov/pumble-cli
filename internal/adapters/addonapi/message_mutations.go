package addonapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// EditMessage edits one explicit channel message.
func (client *Client) EditMessage(ctx context.Context, messageRef targeting.MessageReference, text string) error {
	if strings.TrimSpace(messageRef.ChannelID) == "" && strings.TrimSpace(messageRef.ChannelName) == "" {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "edit target is missing channel context")
	}
	body := map[string]any{
		"messageId": strings.TrimSpace(messageRef.MessageID),
		"text":      text,
	}
	if channelID := strings.TrimSpace(messageRef.ChannelID); channelID != "" {
		body["channelId"] = channelID
	} else if channelName := strings.TrimSpace(messageRef.ChannelName); channelName != "" {
		body["channel"] = channelName
	}

	request, err := client.NewRequest(ctx, http.MethodPost, "/editMessage", nil, body)
	if err != nil {
		return err
	}
	return client.DoJSON(request, nil)
}

// DeleteMessage deletes one explicit channel message.
func (client *Client) DeleteMessage(ctx context.Context, messageRef targeting.MessageReference) error {
	if strings.TrimSpace(messageRef.ChannelID) == "" && strings.TrimSpace(messageRef.ChannelName) == "" {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "delete target is missing channel context")
	}
	query := url.Values{}
	query.Set("messageId", strings.TrimSpace(messageRef.MessageID))
	if channelID := strings.TrimSpace(messageRef.ChannelID); channelID != "" {
		query.Set("channelId", channelID)
	} else if channelName := strings.TrimSpace(messageRef.ChannelName); channelName != "" {
		query.Set("channel", channelName)
	}

	request, err := client.NewRequest(ctx, http.MethodDelete, "/deleteMessage", query, nil)
	if err != nil {
		return err
	}
	return client.DoJSON(request, nil)
}
