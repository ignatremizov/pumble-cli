package addonapi

import (
	"context"
	"net/http"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
)

// SendChannelMessage sends one message to one selected channel by canonical channel ID or exact name.
func (client *Client) SendChannelMessage(ctx context.Context, selector messaging.ChannelSelector, text string) (messaging.SourceMessage, error) {
	body := map[string]any{
		"text": text,
	}

	switch {
	case strings.TrimSpace(selector.ChannelID) != "":
		body["channelId"] = strings.TrimSpace(selector.ChannelID)
	case strings.TrimSpace(selector.ChannelName) != "":
		body["channel"] = strings.TrimSpace(selector.ChannelName)
	default:
		return messaging.SourceMessage{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel selector is missing a canonical value")
	}

	request, err := client.NewRequest(ctx, http.MethodPost, "/sendMessage", nil, body)
	if err != nil {
		return messaging.SourceMessage{}, err
	}

	var response messaging.SourceMessage
	if err := client.DoJSON(request, &response); err != nil {
		return messaging.SourceMessage{}, err
	}
	return response, nil
}
