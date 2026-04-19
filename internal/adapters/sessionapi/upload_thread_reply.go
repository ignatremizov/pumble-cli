package sessionapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// SendThreadReplyUploadedMessage finalizes the inferred thread-reply upload flow.
func (client UploadClient) SendThreadReplyUploadedMessage(
	ctx context.Context,
	source files.SessionSource,
	messageRef targeting.MessageReference,
	text string,
	file files.Reference,
) (targeting.MessageReference, error) {
	channelID := strings.TrimSpace(messageRef.ChannelID)
	rootMessageID := strings.TrimSpace(messageRef.MessageID)
	if channelID == "" || rootMessageID == "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "uploaded thread reply requires channelId and root messageId")
	}

	// This request shape is inferred from the validated channel-message upload flow plus explicit thread semantics.
	draftLocalID := localID()
	messageLocalID := localID()
	lastUpdate := time.Now().UnixMilli()

	draftRequest, err := client.newWebRequest(
		ctx,
		source,
		http.MethodPost,
		"/workspaces/"+source.WorkspaceID+"/workspaceUsers/"+source.WorkspaceUserID+"/drafts",
		nil,
		map[string]any{
			"text":              text,
			"blocks":            richTextBlocks(text),
			"files":             []string{file.FileID},
			"destination":       map[string]any{"channelId": channelID, "users": []string{}},
			"alsoSendToChannel": false,
			"localDraftId":      draftLocalID,
			"quoteId":           nil,
			"threadRootId":      rootMessageID,
			"lastUpdate":        lastUpdate,
		},
	)
	if err != nil {
		return targeting.MessageReference{}, err
	}
	var draft struct {
		ID      string `json:"id"`
		LocalID string `json:"localId"`
	}
	if err := client.doJSON(draftRequest, &draft); err != nil {
		return targeting.MessageReference{}, err
	}

	sendRequest, err := client.newWebRequest(
		ctx,
		source,
		http.MethodPost,
		"/workspaces/"+source.WorkspaceID+"/channels/"+channelID+"/workspaceUsers/"+source.WorkspaceUserID+"/messages",
		nil,
		map[string]any{
			"text":         text,
			"blocks":       richTextBlocks(text),
			"files":        []string{file.FileID},
			"pLocalId":     messageLocalID,
			"retryNum":     0,
			"draftId":      draft.ID,
			"localDraftId": draft.LocalID,
			"quoteId":      nil,
			"threadRootId": rootMessageID,
		},
	)
	if err != nil {
		return targeting.MessageReference{}, err
	}
	var response struct {
		ID        string `json:"id"`
		ChannelID string `json:"channelId"`
	}
	if err := client.doJSON(sendRequest, &response); err != nil {
		return targeting.MessageReference{}, err
	}

	return targeting.MessageReference{
		MessageID:           strings.TrimSpace(response.ID),
		ConversationKind:    "thread_reply",
		ChannelID:           firstNonEmpty(strings.TrimSpace(response.ChannelID), channelID),
		ChannelName:         strings.TrimSpace(messageRef.ChannelName),
		ThreadRootMessageID: rootMessageID,
	}, nil
}
