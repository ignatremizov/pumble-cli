package addonapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// AddReaction adds one reaction to one explicit message reference.
func (client *Client) AddReaction(ctx context.Context, messageRef targeting.MessageReference, emoji string) error {
	request, err := client.NewRequest(ctx, http.MethodPost, "/addReaction", nil, map[string]any{
		"messageId": strings.TrimSpace(messageRef.MessageID),
		"reaction":  strings.TrimSpace(emoji),
	})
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

	request, err := client.NewRequest(ctx, http.MethodDelete, "/removeReaction", query, nil)
	if err != nil {
		return err
	}
	return client.DoJSON(request, nil)
}
