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

func TestSessionAPIThreadUploadCarriesThreadRootFields(t *testing.T) {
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
		case "/workspaces/ws_123/channels/c_123/workspaceUsers/wu_456/messages":
			if err := json.NewDecoder(r.Body).Decode(&seenSend); err != nil {
				t.Fatalf("Decode(send body) error = %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"m_reply","channelId":"c_123"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := sessionapi.ThreadReplyUploader{UploadClient: sessionapi.UploadClient{WebBaseURL: server.URL}}
	source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}
	file := files.Reference{FileID: "f_123", Name: "design.pdf"}
	messageRef := targeting.MessageReference{MessageID: "m_root", ChannelID: "c_123", ChannelName: "bot"}

	reply, err := client.SendThreadReplyUploadedMessage(context.Background(), source, messageRef, "reply with attachment", file)
	if err != nil {
		t.Fatalf("SendThreadReplyUploadedMessage() error = %v", err)
	}
	if reply.ThreadRootMessageID != "m_root" {
		t.Fatalf("reply.ThreadRootMessageID = %q, want %q", reply.ThreadRootMessageID, "m_root")
	}
	if seenDraft["threadRootId"] != "m_root" || seenSend["threadRootId"] != "m_root" {
		t.Fatalf("thread root fields = %#v / %#v, want m_root", seenDraft["threadRootId"], seenSend["threadRootId"])
	}
}

func TestSessionAPIThreadUploadOmitsAuthoredTextWhenBlank(t *testing.T) {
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
		case "/workspaces/ws_123/channels/c_123/workspaceUsers/wu_456/messages":
			if err := json.NewDecoder(r.Body).Decode(&seenSend); err != nil {
				t.Fatalf("Decode(send body) error = %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"m_reply","channelId":"c_123"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := sessionapi.ThreadReplyUploader{UploadClient: sessionapi.UploadClient{WebBaseURL: server.URL}}
	source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}
	file := files.Reference{FileID: "f_123", Name: "design.pdf"}
	messageRef := targeting.MessageReference{MessageID: "m_root", ChannelID: "c_123", ChannelName: "bot"}

	if _, err := client.SendThreadReplyUploadedMessage(context.Background(), source, messageRef, "", file); err != nil {
		t.Fatalf("SendThreadReplyUploadedMessage() error = %v", err)
	}
	if _, ok := seenDraft["text"]; ok {
		t.Fatalf("draft text = %#v, want omitted", seenDraft["text"])
	}
	if _, ok := seenDraft["blocks"]; ok {
		t.Fatalf("draft blocks = %#v, want omitted", seenDraft["blocks"])
	}
	if _, ok := seenSend["text"]; ok {
		t.Fatalf("send text = %#v, want omitted", seenSend["text"])
	}
	if _, ok := seenSend["blocks"]; ok {
		t.Fatalf("send blocks = %#v, want omitted", seenSend["blocks"])
	}
}

func TestSessionAPIThreadUploadUsesCanonicalRootWhenTargetMessageIsReply(t *testing.T) {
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
		case "/workspaces/ws_123/channels/c_123/workspaceUsers/wu_456/messages":
			if err := json.NewDecoder(r.Body).Decode(&seenSend); err != nil {
				t.Fatalf("Decode(send body) error = %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"m_reply_2","channelId":"c_123"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := sessionapi.ThreadReplyUploader{UploadClient: sessionapi.UploadClient{WebBaseURL: server.URL}}
	source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}
	file := files.Reference{FileID: "f_123", Name: "design.pdf"}
	messageRef := targeting.MessageReference{MessageID: "m_child", ChannelID: "c_123", ChannelName: "bot", ThreadRootMessageID: "m_root"}

	reply, err := client.SendThreadReplyUploadedMessage(context.Background(), source, messageRef, "reply with attachment", file)
	if err != nil {
		t.Fatalf("SendThreadReplyUploadedMessage() error = %v", err)
	}
	if reply.ThreadRootMessageID != "m_root" {
		t.Fatalf("reply.ThreadRootMessageID = %q, want %q", reply.ThreadRootMessageID, "m_root")
	}
	if seenDraft["threadRootId"] != "m_root" || seenSend["threadRootId"] != "m_root" {
		t.Fatalf("thread root fields = %#v / %#v, want canonical root m_root", seenDraft["threadRootId"], seenSend["threadRootId"])
	}
}

func TestSessionAPIThreadUploadRejectsMissingDraftOrMessageIdentifiers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		draftResponse string
		sendResponse  string
	}{
		{name: "missing draft id", draftResponse: `{"localId":"local_draft_1"}`},
		{name: "missing draft local id", draftResponse: `{"id":"draft_1"}`},
		{name: "missing message id", draftResponse: `{"id":"draft_1","localId":"local_draft_1"}`, sendResponse: `{"channelId":"c_123"}`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/workspaces/ws_123/workspaceUsers/wu_456/drafts":
					_, _ = w.Write([]byte(testCase.draftResponse))
				case "/workspaces/ws_123/channels/c_123/workspaceUsers/wu_456/messages":
					_, _ = w.Write([]byte(testCase.sendResponse))
				default:
					t.Fatalf("unexpected path: %s", r.URL.Path)
				}
			}))
			defer server.Close()

			client := sessionapi.ThreadReplyUploader{UploadClient: sessionapi.UploadClient{WebBaseURL: server.URL}}
			source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}
			file := files.Reference{FileID: "f_123", Name: "design.pdf"}
			messageRef := targeting.MessageReference{MessageID: "m_root", ChannelID: "c_123", ChannelName: "bot"}

			_, err := client.SendThreadReplyUploadedMessage(context.Background(), source, messageRef, "reply with attachment", file)
			if err == nil {
				t.Fatal("SendThreadReplyUploadedMessage() error = nil, want missing-identifier failure")
			}
		})
	}
}
