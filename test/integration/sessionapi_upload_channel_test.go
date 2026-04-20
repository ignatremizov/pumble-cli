package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/sessionapi"
	"github.com/ignat/pumble-cli/internal/core/auth"
	"github.com/ignat/pumble-cli/internal/core/files"
)

func TestSessionAPIChannelUploadUsesValidatedRequestShapes(t *testing.T) {
	t.Parallel()

	var seenDraft map[string]any
	var seenSend map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/listUsers":
			_, _ = w.Write([]byte(`[]`))
		case "/listChannels":
			_, _ = w.Write([]byte(`[{"channel":{"id":"c_123","name":"bot","channelType":"PUBLIC"},"users":[]}]`))
		case "/workspaces/ws_123/workspaceUsers/wu_456/files/getUploadToken":
			_, _ = w.Write([]byte(`{"token":"upload-token"}`))
		case "/upload/files":
			if got := r.Header.Get("AuthToken"); got != "upload-token" {
				t.Fatalf("upload AuthToken = %q, want %q", got, "upload-token")
			}
			_, _ = w.Write([]byte(`{"original":{"id":"orig_1","name":"design.pdf","path":"ws/u/f/loc/design.pdf"},"thumbs":[],"signature":"sig_1"}`))
		case "/workspaces/ws_123/workspaceUsers/wu_456/files/completeUpload":
			_, _ = w.Write([]byte(`{"id":"f_123","name":"design.pdf","mimeType":"application/pdf","path":"https://files.example/design.pdf"}`))
		case "/workspaces/ws_123/workspaceUsers/wu_456/drafts":
			if err := json.NewDecoder(r.Body).Decode(&seenDraft); err != nil {
				t.Fatalf("Decode(draft body) error = %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"draft_1","localId":"local_draft_1"}`))
		case "/workspaces/ws_123/channels/c_123/workspaceUsers/wu_456/messages":
			if err := json.NewDecoder(r.Body).Decode(&seenSend); err != nil {
				t.Fatalf("Decode(send body) error = %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123"}`))
		case "/fetchMessage":
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123","files":[{"id":"f_123","name":"design.pdf","path":"https://files.example/design.pdf"}]}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	path := writeFixtureUploadFile(t)
	input, err := files.ValidateLocalInput(path)
	if err != nil {
		t.Fatalf("ValidateLocalInput() error = %v", err)
	}

	uploadClient := sessionapi.UploadClient{WebBaseURL: server.URL, FilesBaseURL: server.URL}
	source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}

	if _, err := uploadClient.GetUploadToken(context.Background(), source, input); err != nil {
		t.Fatalf("GetUploadToken() error = %v", err)
	}
	binary, err := uploadClient.UploadBytes(context.Background(), "upload-token", input)
	if err != nil {
		t.Fatalf("UploadBytes() error = %v", err)
	}
	file, err := uploadClient.CompleteUpload(context.Background(), source, binary)
	if err != nil {
		t.Fatalf("CompleteUpload() error = %v", err)
	}

	uploader := sessionapi.ChannelMessageUploader{
		UploadClient: uploadClient,
		Addon: addonapi.NewClient(addonapi.Options{
			BaseURL: server.URL,
			Credential: auth.ActiveCredentials{
				APIKey: "test-key",
				Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
			},
		}),
	}
	if _, err := uploader.ListConversations(context.Background()); err != nil {
		t.Fatalf("ListConversations() error = %v", err)
	}
	if _, err := uploader.SendChannelUploadedMessage(context.Background(), source, "c_123", "bot", "latest draft", file); err != nil {
		t.Fatalf("SendChannelUploadedMessage() error = %v", err)
	}

	if got, _ := seenDraft["destination"].(map[string]any); got["channelId"] != "c_123" {
		t.Fatalf("draft destination = %#v, want channelId c_123", seenDraft["destination"])
	}
	if got, _ := seenDraft["files"].([]any); len(got) != 1 || got[0] != "f_123" {
		t.Fatalf("draft files = %#v, want file id", seenDraft["files"])
	}
	if got, _ := seenSend["files"].([]any); len(got) != 1 || got[0] != "f_123" {
		t.Fatalf("send files = %#v, want file id", seenSend["files"])
	}
	if seenSend["draftId"] != "draft_1" || seenSend["localDraftId"] != "local_draft_1" {
		t.Fatalf("send draft linkage = %#v / %#v, want draft ids", seenSend["draftId"], seenSend["localDraftId"])
	}
}

func TestSessionAPIChannelUploadOmitsAuthoredTextWhenBlank(t *testing.T) {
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
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123"}`))
		case "/fetchMessage":
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123","files":[{"id":"f_123","name":"design.pdf","path":"https://files.example/design.pdf"}]}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	uploader := sessionapi.ChannelMessageUploader{UploadClient: sessionapi.UploadClient{WebBaseURL: server.URL}}
	source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}
	file := files.Reference{FileID: "f_123", Name: "design.pdf"}

	if _, err := uploader.SendChannelUploadedMessage(context.Background(), source, "c_123", "bot", "", file); err != nil {
		t.Fatalf("SendChannelUploadedMessage() error = %v", err)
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

func TestSessionAPIChannelUploadRejectsMissingDraftOrMessageIdentifiers(t *testing.T) {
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

			uploader := sessionapi.ChannelMessageUploader{UploadClient: sessionapi.UploadClient{WebBaseURL: server.URL}}
			source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}
			file := files.Reference{FileID: "f_123", Name: "design.pdf"}

			_, err := uploader.SendChannelUploadedMessage(context.Background(), source, "c_123", "bot", "latest draft", file)
			if err == nil {
				t.Fatal("SendChannelUploadedMessage() error = nil, want missing-identifier failure")
			}
		})
	}
}

func TestSessionAPICompleteUploadRejectsMissingFileID(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/workspaces/ws_123/workspaceUsers/wu_456/files/completeUpload":
			_, _ = w.Write([]byte(`{"name":"design.pdf","mimeType":"application/pdf","path":"https://files.example/design.pdf"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	uploadClient := sessionapi.UploadClient{WebBaseURL: server.URL}
	source := files.SessionSource{AuthToken: "session-token", WorkspaceID: "ws_123", WorkspaceUserID: "wu_456"}
	_, err := uploadClient.CompleteUpload(context.Background(), source, files.UploadedBinary{
		Original:  map[string]any{"id": "orig_1", "path": "design.pdf"},
		Signature: "sig_1",
	})
	if err == nil {
		t.Fatal("CompleteUpload() error = nil, want missing-file-id rejection")
	}
}

func writeFixtureUploadFile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "design.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4 fixture"), 0o600); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
	return path
}
