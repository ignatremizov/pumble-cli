package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ignat/pumble-cli/internal/adapters/sessionapi"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func TestSessionAPIDirectMessageUploadCarriesDestinationUsers(t *testing.T) {
	t.Parallel()

	var seenDraft map[string]any
	var seenSend map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/workspaces/ws_123/workspaceUsers/wu_456/drafts":
			if err := json.NewDecoder(r.Body).Decode(&seenDraft); err != nil {
				t.Fatalf("Decode(draft body) error = %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"draft_1","localId":"local_draft_1"}`))
		case "/workspaces/ws_123/workspaceUsers/wu_456/messages":
			if err := json.NewDecoder(r.Body).Decode(&seenSend); err != nil {
				t.Fatalf("Decode(send body) error = %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"m_dm"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	uploader := sessionapi.DirectMessageUploader{UploadClient: sessionapi.UploadClient{WebBaseURL: server.URL}}
	source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}
	file := files.Reference{FileID: "f_123", Name: "design.pdf"}
	target := targeting.ResolvedTarget{Kind: targeting.TargetUser, UserID: "u_123", Email: "ann@example.com"}

	result, err := uploader.SendDirectMessageUploaded(context.Background(), source, target, "sharing the file", file)
	if err != nil {
		t.Fatalf("SendDirectMessageUploaded() error = %v", err)
	}
	if result.ConversationKind != "dm" {
		t.Fatalf("result.ConversationKind = %q, want %q", result.ConversationKind, "dm")
	}
	draftDestination, _ := seenDraft["destination"].(map[string]any)
	sendDestination, _ := seenSend["destination"].(map[string]any)
	if users, _ := draftDestination["users"].([]any); len(users) != 1 || users[0] != "u_123" {
		t.Fatalf("draft destination users = %#v, want [u_123]", draftDestination["users"])
	}
	if users, _ := sendDestination["users"].([]any); len(users) != 1 || users[0] != "u_123" {
		t.Fatalf("send destination users = %#v, want [u_123]", sendDestination["users"])
	}
}
