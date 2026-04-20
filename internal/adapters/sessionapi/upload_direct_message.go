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
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// DirectMessageUploader combines addon-backed user lookup with the inferred direct-message upload/send flow.
type DirectMessageUploader struct {
	UploadClient
	Addon *addonapi.Client
}

// ListUsers returns the visible user set used for direct-message resolution.
func (uploader DirectMessageUploader) ListUsers(ctx context.Context) ([]discovery.User, error) {
	if uploader.Addon == nil {
		return nil, coreerrors.New(coreerrors.CodeCredentialMissing, coreerrors.StageAuth, "addon credentials are required to resolve visible direct-message recipients")
	}
	return uploader.Addon.ListUsers(ctx)
}

// SendDirectMessageUploaded finalizes the inferred direct-message upload flow.
func (uploader DirectMessageUploader) SendDirectMessageUploaded(
	ctx context.Context,
	source files.SessionSource,
	target targeting.ResolvedTarget,
	text string,
	file files.Reference,
) (targeting.MessageReference, error) {
	userID := strings.TrimSpace(target.UserID)
	if userID == "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "uploaded direct message requires a resolved userId")
	}

	// This request shape is inferred from the validated channel-message upload flow plus DM draft destination semantics.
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
				"destination":       map[string]any{"users": []string{userID}},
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
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "direct-message upload draft response omitted required identifiers")
	}

	sendRequest, err := uploader.newWebRequest(
		ctx,
		source,
		http.MethodPost,
		"/workspaces/"+source.WorkspaceID+"/workspaceUsers/"+source.WorkspaceUserID+"/messages",
		nil,
		func() map[string]any {
			payload := map[string]any{
				"files":        []string{file.FileID},
				"destination":  map[string]any{"users": []string{userID}},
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
		ID string `json:"id"`
	}
	if err := uploader.doJSON(sendRequest, &response); err != nil {
		return targeting.MessageReference{}, err
	}
	if strings.TrimSpace(response.ID) == "" {
		return targeting.MessageReference{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "direct-message upload send response omitted message id")
	}

	return targeting.MessageReference{
		MessageID:        strings.TrimSpace(response.ID),
		ConversationKind: "dm",
	}, nil
}
