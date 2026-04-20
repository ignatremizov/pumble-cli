package sessionapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ChannelMessageUploader combines addon-backed lookup with session-backed upload/send stages.
type ChannelMessageUploader struct {
	UploadClient
	Addon *addonapi.Client
}

// ListConversations returns the visible conversation set used for target resolution.
func (uploader ChannelMessageUploader) ListConversations(ctx context.Context) ([]discovery.Conversation, error) {
	return uploader.Addon.ListConversations(ctx)
}

// GetChannel resolves one visible channel by exact selector.
func (uploader ChannelMessageUploader) GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error) {
	return uploader.Addon.GetChannel(ctx, channelID, channelName)
}

// SendChannelUploadedMessage finalizes the validated channel-message upload flow.
func (uploader ChannelMessageUploader) SendChannelUploadedMessage(
	ctx context.Context,
	source files.SessionSource,
	channelID string,
	channelName string,
	text string,
	file files.Reference,
) (targeting.MessageReference, error) {
	channelID = strings.TrimSpace(channelID)
	if channelID == "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "uploaded channel message requires channelId")
	}

	draftLocalID := localID()
	messageLocalID := localID()
	lastUpdate := time.Now().UnixMilli()

	draftRequest, err := uploader.newWebRequest(
		ctx,
		source,
		http.MethodPost,
		"/workspaces/"+source.WorkspaceID+"/workspaceUsers/"+source.WorkspaceUserID+"/drafts",
		nil,
		func() map[string]any {
			payload := map[string]any{
				"files":             []string{file.FileID},
				"destination":       map[string]any{"channelId": channelID, "users": []string{}},
				"alsoSendToChannel": false,
				"localDraftId":      draftLocalID,
				"quoteId":           nil,
				"lastUpdate":        lastUpdate,
			}
			applyOptionalAuthoredText(payload, text)
			return payload
		}(),
	)
	if err != nil {
		return targeting.MessageReference{}, err
	}
	var draft struct {
		ID      string `json:"id"`
		LocalID string `json:"localId"`
	}
	if err := uploader.doJSON(draftRequest, &draft); err != nil {
		return targeting.MessageReference{}, err
	}
	if strings.TrimSpace(draft.ID) == "" || strings.TrimSpace(draft.LocalID) == "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "channel upload draft response omitted required identifiers")
	}

	sendRequest, err := uploader.newWebRequest(
		ctx,
		source,
		http.MethodPost,
		"/workspaces/"+source.WorkspaceID+"/channels/"+channelID+"/workspaceUsers/"+source.WorkspaceUserID+"/messages",
		nil,
		func() map[string]any {
			payload := map[string]any{
				"files":        []string{file.FileID},
				"pLocalId":     messageLocalID,
				"retryNum":     0,
				"draftId":      draft.ID,
				"localDraftId": draft.LocalID,
				"quoteId":      nil,
			}
			applyOptionalAuthoredText(payload, text)
			return payload
		}(),
	)
	if err != nil {
		return targeting.MessageReference{}, err
	}
	var response struct {
		ID        string `json:"id"`
		ChannelID string `json:"channelId"`
	}
	if err := uploader.doJSON(sendRequest, &response); err != nil {
		return targeting.MessageReference{}, err
	}
	if strings.TrimSpace(response.ID) == "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "channel upload send response omitted message id")
	}
	if returnedChannelID := strings.TrimSpace(response.ChannelID); returnedChannelID != "" && returnedChannelID != channelID {
		return targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "channel upload send response referenced a different channel"),
			map[string]any{"channelId": channelID, "returnedChannelId": returnedChannelID, "messageId": strings.TrimSpace(response.ID)},
		)
	}
	if uploader.Addon != nil {
		created, err := uploader.Addon.FetchMessage(ctx, messaging.ChannelSelector{ChannelID: channelID}, strings.TrimSpace(response.ID))
		if err != nil {
			return targeting.MessageReference{}, err
		}
		if !messageIncludesUploadedFile(created, file.FileID) {
			return targeting.MessageReference{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "channel upload send response did not include the uploaded file"),
				map[string]any{"messageId": strings.TrimSpace(response.ID), "fileId": file.FileID},
			)
		}
	}

	return targeting.MessageReference{
		MessageID:        strings.TrimSpace(response.ID),
		ConversationKind: "channel",
		ChannelID:        firstNonEmpty(strings.TrimSpace(response.ChannelID), channelID),
		ChannelName:      strings.TrimSpace(channelName),
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
