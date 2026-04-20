package sessionapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/core/auth"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func TestThreadReplyUploaderTreatsAddonFetchVerificationAsBestEffort(t *testing.T) {
	t.Parallel()

	webServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/workspaces/ws_123/workspaceUsers/wu_456/drafts":
			_, _ = w.Write([]byte(`{"id":"draft_123","localId":"local_123"}`))
		case "/workspaces/ws_123/channels/c_123/workspaceUsers/wu_456/messages":
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123"}`))
		default:
			t.Fatalf("unexpected web path: %s", r.URL.Path)
		}
	}))
	defer webServer.Close()

	addonServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fetchMessage" {
			t.Fatalf("unexpected addon path: %s", r.URL.Path)
		}
		http.Error(w, "lagging addon surface", http.StatusBadGateway)
	}))
	defer addonServer.Close()

	uploader := ThreadReplyUploader{
		UploadClient: UploadClient{WebBaseURL: webServer.URL, HTTPClient: webServer.Client()},
		Addon: addonapi.NewClient(addonapi.Options{
			BaseURL: addonServer.URL,
			Credential: auth.ActiveCredentials{
				APIKey: "saved-key",
				Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
			},
		}),
	}

	messageRef, err := uploader.SendThreadReplyUploadedMessage(
		context.Background(),
		files.SessionSource{WorkspaceID: "ws_123", WorkspaceUserID: "wu_456", AuthToken: "token"},
		targeting.MessageReference{MessageID: "m_root", ChannelID: "c_123", ChannelName: "bot", ThreadRootMessageID: "m_root"},
		"hello",
		files.Reference{FileID: "f_123", Name: "design.pdf"},
	)
	if err != nil {
		t.Fatalf("SendThreadReplyUploadedMessage() error = %v", err)
	}
	if messageRef.MessageID != "m_123" {
		t.Fatalf("messageRef.MessageID = %q, want %q", messageRef.MessageID, "m_123")
	}
}

func TestThreadReplyUploaderRejectsFetchedMessageWithoutThreadRootOrFile(t *testing.T) {
	t.Parallel()

	webServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/workspaces/ws_123/workspaceUsers/wu_456/drafts":
			_, _ = w.Write([]byte(`{"id":"draft_123","localId":"local_123"}`))
		case "/workspaces/ws_123/channels/c_123/workspaceUsers/wu_456/messages":
			_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123"}`))
		default:
			t.Fatalf("unexpected web path: %s", r.URL.Path)
		}
	}))
	defer webServer.Close()

	addonServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fetchMessage" {
			t.Fatalf("unexpected addon path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"m_123","channelId":"c_123","threadReplyInfo":{"threadRootId":"m_other"},"files":[]}`))
	}))
	defer addonServer.Close()

	uploader := ThreadReplyUploader{
		UploadClient: UploadClient{WebBaseURL: webServer.URL, HTTPClient: webServer.Client()},
		Addon: addonapi.NewClient(addonapi.Options{
			BaseURL: addonServer.URL,
			Credential: auth.ActiveCredentials{
				APIKey: "saved-key",
				Source: auth.CredentialSource{Kind: auth.CredentialSourceSaved},
			},
		}),
	}

	if _, err := uploader.SendThreadReplyUploadedMessage(
		context.Background(),
		files.SessionSource{WorkspaceID: "ws_123", WorkspaceUserID: "wu_456", AuthToken: "token"},
		targeting.MessageReference{MessageID: "m_root", ChannelID: "c_123", ChannelName: "bot", ThreadRootMessageID: "m_root"},
		"hello",
		files.Reference{FileID: "f_123", Name: "design.pdf"},
	); err == nil {
		t.Fatal("SendThreadReplyUploadedMessage() error = nil, want verification failure")
	}
}
