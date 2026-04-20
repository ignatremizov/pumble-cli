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

// ThreadReplyUploader combines optional addon-backed channel lookup with session-backed upload/send stages.
type ThreadReplyUploader struct {
	UploadClient
	Addon *addonapi.Client
}

// GetChannel resolves one visible channel when thread-reply uploads start from --channel-name.
func (uploader ThreadReplyUploader) GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error) {
	if uploader.Addon == nil {
		return discovery.Conversation{}, coreerrors.New(coreerrors.CodeCredentialMissing, coreerrors.StageAuth, "channel-name thread uploads require addon credentials to resolve the visible channel")
	}
	return uploader.Addon.GetChannel(ctx, channelID, channelName)
}

// FetchMessage verifies that the explicit thread root is still visible before upload bytes are transferred.
func (uploader ThreadReplyUploader) FetchMessage(ctx context.Context, channelID, channelName, messageID string) (files.SourceMessageSnapshot, error) {
	if uploader.Addon == nil {
		return files.SourceMessageSnapshot{}, coreerrors.New(coreerrors.CodeCredentialMissing, coreerrors.StageAuth, "thread uploads require addon credentials to verify the visible root message")
	}
	selector := messaging.ChannelSelector{ChannelName: strings.TrimSpace(channelName)}
	if trimmedChannelID := strings.TrimSpace(channelID); trimmedChannelID != "" {
		selector = messaging.ChannelSelector{ChannelID: trimmedChannelID}
	}
	message, err := uploader.Addon.FetchMessage(ctx, selector, messageID)
	if err != nil {
		return files.SourceMessageSnapshot{}, err
	}
	return files.SourceMessageSnapshot{
		ID:                  message.ID,
		ChannelID:           message.ChannelID,
		ThreadRootMessageID: firstNonEmpty(mapStringValue(message.ThreadReplyInfo, "threadRootId"), mapStringValue(message.ThreadReplyInfo, "threadRootMessageId")),
	}, nil
}

// SendThreadReplyUploadedMessage finalizes the inferred thread-reply upload flow.
func (uploader ThreadReplyUploader) SendThreadReplyUploadedMessage(
	ctx context.Context,
	source files.SessionSource,
	messageRef targeting.MessageReference,
	text string,
	file files.Reference,
) (targeting.MessageReference, error) {
	channelID := strings.TrimSpace(messageRef.ChannelID)
	rootMessageID := firstNonEmpty(strings.TrimSpace(messageRef.ThreadRootMessageID), strings.TrimSpace(messageRef.MessageID))
	if channelID == "" || rootMessageID == "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "uploaded thread reply requires channelId and root messageId")
	}

	// This request shape is inferred from the validated channel-message upload flow plus explicit thread semantics.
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
				"threadRootId":      rootMessageID,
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
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "thread-reply upload draft response omitted required identifiers")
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
				"threadRootId": rootMessageID,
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
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "thread-reply upload send response omitted message id")
	}
	if returnedChannelID := strings.TrimSpace(response.ChannelID); returnedChannelID != "" && returnedChannelID != channelID {
		return targeting.MessageReference{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "thread-reply upload send response referenced a different channel"),
			map[string]any{"channelId": channelID, "returnedChannelId": returnedChannelID, "messageId": strings.TrimSpace(response.ID)},
		)
	}
	if uploader.Addon != nil {
		created, err := uploader.Addon.FetchMessage(ctx, messaging.ChannelSelector{ChannelID: channelID}, strings.TrimSpace(response.ID))
		if err != nil {
			return targeting.MessageReference{}, err
		}
		createdRootID := firstNonEmpty(mapStringValue(created.ThreadReplyInfo, "threadRootId"), mapStringValue(created.ThreadReplyInfo, "threadRootMessageId"))
		if strings.TrimSpace(createdRootID) != rootMessageID {
			return targeting.MessageReference{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "thread-reply upload send response is not threaded under the selected root"),
				map[string]any{"messageId": strings.TrimSpace(response.ID), "threadRootMessageId": rootMessageID, "fetchedThreadRootMessageId": strings.TrimSpace(createdRootID)},
			)
		}
		if !messageIncludesUploadedFile(created, file.FileID) {
			return targeting.MessageReference{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "thread-reply upload send response did not include the uploaded file"),
				map[string]any{"messageId": strings.TrimSpace(response.ID), "fileId": file.FileID},
			)
		}
	}

	return targeting.MessageReference{
		MessageID:           strings.TrimSpace(response.ID),
		ConversationKind:    "thread_reply",
		ChannelID:           firstNonEmpty(strings.TrimSpace(response.ChannelID), channelID),
		ChannelName:         strings.TrimSpace(messageRef.ChannelName),
		ThreadRootMessageID: rootMessageID,
	}, nil
}

func messageIncludesUploadedFile(message messaging.SourceMessage, fileID string) bool {
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		return false
	}
	for _, file := range message.Files {
		if strings.TrimSpace(mapStringValue(file, "id")) == fileID {
			return true
		}
	}
	for _, attachment := range message.Attachments {
		if strings.TrimSpace(mapStringValue(attachment, "id")) == fileID {
			return true
		}
	}
	return false
}

func mapStringValue(values map[string]any, key string) string {
	if values == nil {
		return ""
	}
	raw, ok := values[key]
	if !ok {
		return ""
	}
	value, _ := raw.(string)
	return strings.TrimSpace(value)
}
