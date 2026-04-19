package addonapi

import (
	"context"
	"net/http"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// SendReply sends one reply to one explicit channel message reference.
func (client *Client) SendReply(ctx context.Context, messageRef targeting.MessageReference, text string) (messaging.SourceMessage, error) {
	body := map[string]any{
		"messageId": strings.TrimSpace(messageRef.MessageID),
		"text":      text,
	}

	switch {
	case strings.TrimSpace(messageRef.ChannelID) != "":
		body["channelId"] = strings.TrimSpace(messageRef.ChannelID)
	case strings.TrimSpace(messageRef.ChannelName) != "":
		body["channel"] = strings.TrimSpace(messageRef.ChannelName)
	default:
		return messaging.SourceMessage{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply target is missing channel context")
	}

	request, err := client.NewRequest(ctx, http.MethodPost, "/sendReply", nil, body)
	if err != nil {
		return messaging.SourceMessage{}, err
	}

	var response messaging.SourceMessage
	if err := client.DoJSON(request, &response); err != nil {
		return messaging.SourceMessage{}, err
	}
	return response, nil
}
