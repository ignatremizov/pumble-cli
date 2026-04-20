package sessionapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
)

const (
	defaultWebBaseURL   = "https://api-ga.pumble.com"
	defaultFilesBaseURL = "https://files.pumble.com"
	defaultAppVersion   = "web/2.7.0"
)

// UploadClient performs session-backed web/file-host upload requests.
type UploadClient struct {
	WebBaseURL   string
	FilesBaseURL string
	HTTPClient   *http.Client
	AppVersion   string
}

func (client UploadClient) httpClient() *http.Client {
	if client.HTTPClient != nil {
		return client.HTTPClient
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func (client UploadClient) webBaseURL() string {
	baseURL := strings.TrimRight(strings.TrimSpace(client.WebBaseURL), "/")
	if baseURL == "" {
		return defaultWebBaseURL
	}
	return baseURL
}

func (client UploadClient) filesBaseURL() string {
	baseURL := strings.TrimRight(strings.TrimSpace(client.FilesBaseURL), "/")
	if baseURL == "" {
		return defaultFilesBaseURL
	}
	return baseURL
}

func (client UploadClient) appVersion() string {
	version := strings.TrimSpace(client.AppVersion)
	if version == "" {
		return defaultAppVersion
	}
	return version
}

// GetUploadToken requests one short-lived upload token for the validated local file.
func (client UploadClient) GetUploadToken(ctx context.Context, source files.SessionSource, input files.LocalInput) (string, error) {
	request, err := client.newWebRequest(
		ctx,
		source,
		http.MethodPost,
		"/workspaces/"+source.WorkspaceID+"/workspaceUsers/"+source.WorkspaceUserID+"/files/getUploadToken",
		nil,
		map[string]any{
			"filename": input.Name,
			"length":   input.SizeBytes,
		},
	)
	if err != nil {
		return "", err
	}

	var response struct {
		Token string `json:"token"`
	}
	if err := client.doJSON(request, &response); err != nil {
		return "", err
	}
	if strings.TrimSpace(response.Token) == "" {
		return "", coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "upload token response omitted token")
	}
	return response.Token, nil
}

// UploadBytes streams one local file to the file host using the short-lived upload token.
func (client UploadClient) UploadBytes(ctx context.Context, uploadToken string, input files.LocalInput) (files.UploadedBinary, error) {
	fd, err := syscall.Open(input.Path, syscall.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return files.UploadedBinary{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to reopen upload file", err)
	}
	file := os.NewFile(uintptr(fd), input.Path)
	defer func() { _ = file.Close() }()
	fileInfo, err := file.Stat()
	if err != nil {
		return files.UploadedBinary{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to inspect reopened upload file", err)
	}
	if !fileInfo.Mode().IsRegular() {
		return files.UploadedBinary{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "upload file must remain a regular file")
	}
	device, inode := filesFileIdentity(fileInfo)
	if input.Device != 0 && input.Inode != 0 && (device != input.Device || inode != input.Inode) {
		return files.UploadedBinary{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "upload file changed after validation")
	}
	if fileInfo.Size() != input.SizeBytes {
		return files.UploadedBinary{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "upload file changed after validation")
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return files.UploadedBinary{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to hash reopened upload file", err)
	}
	if input.DigestSHA != "" && hex.EncodeToString(hasher.Sum(nil)) != input.DigestSHA {
		return files.UploadedBinary{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "upload file changed after validation")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return files.UploadedBinary{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to rewind upload file", err)
	}

	bodyReader, bodyWriter := io.Pipe()
	writer := multipart.NewWriter(bodyWriter)
	copyErrCh := make(chan error, 1)
	go func() {
		part, err := writer.CreateFormFile("file", input.Name)
		if err == nil {
			_, err = io.Copy(part, file)
		}
		if closeErr := writer.Close(); err == nil && closeErr != nil {
			err = closeErr
		}
		if err != nil {
			copyErrCh <- coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "failed to stream upload file", err)
			_ = bodyWriter.CloseWithError(err)
			return
		}
		copyErrCh <- nil
		_ = bodyWriter.Close()
	}()

	requestURL := client.filesBaseURL() + "/upload/files"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, bodyReader)
	if err != nil {
		return files.UploadedBinary{}, coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "failed to create upload-bytes request", err)
	}
	request.Header.Set("Accept", "application/json, text/plain, */*")
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("AuthToken", strings.TrimSpace(uploadToken))
	request.Header.Set("appVersion", client.appVersion())
	request.Header.Set("Origin", "https://app.pumble.com")
	request.Header.Set("Referer", "https://app.pumble.com/")

	var response struct {
		Original  map[string]any   `json:"original"`
		Thumbs    []map[string]any `json:"thumbs"`
		Signature string           `json:"signature"`
	}
	if err := client.doJSON(request, &response); err != nil {
		return files.UploadedBinary{}, err
	}
	if err := <-copyErrCh; err != nil {
		return files.UploadedBinary{}, err
	}
	if len(response.Original) == 0 {
		return files.UploadedBinary{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "upload-bytes response omitted original file metadata")
	}
	if strings.TrimSpace(response.Signature) == "" {
		return files.UploadedBinary{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "upload-bytes response omitted upload signature")
	}
	return files.UploadedBinary{
		Original:  response.Original,
		Thumbs:    response.Thumbs,
		Signature: response.Signature,
	}, nil
}

func filesFileIdentity(info os.FileInfo) (uint64, uint64) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat == nil {
		return 0, 0
	}
	return stat.Dev, stat.Ino
}

// CompleteUpload finalizes the uploaded file and returns the canonical file metadata.
func (client UploadClient) CompleteUpload(ctx context.Context, source files.SessionSource, binary files.UploadedBinary) (files.Reference, error) {
	request, err := client.newWebRequest(
		ctx,
		source,
		http.MethodPost,
		"/workspaces/"+source.WorkspaceID+"/workspaceUsers/"+source.WorkspaceUserID+"/files/completeUpload",
		nil,
		map[string]any{
			"original":  binary.Original,
			"thumbs":    binary.Thumbs,
			"signature": binary.Signature,
		},
	)
	if err != nil {
		return files.Reference{}, err
	}

	var response map[string]any
	if err := client.doJSON(request, &response); err != nil {
		return files.Reference{}, err
	}
	references := files.InspectVisibleReferences([]map[string]any{response}, nil)
	if len(references) != 1 {
		return files.Reference{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "upload finalization did not return one file reference")
	}
	if strings.TrimSpace(references[0].FileID) == "" {
		return files.Reference{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "upload finalization omitted file id")
	}
	return references[0], nil
}

func (client UploadClient) newWebRequest(
	ctx context.Context,
	source files.SessionSource,
	method string,
	endpoint string,
	query url.Values,
	body any,
) (*http.Request, error) {
	requestURL, err := url.Parse(client.webBaseURL())
	if err != nil {
		return nil, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "invalid session API base URL", err)
	}
	requestURL.Path = path.Join(requestURL.Path, endpoint)
	if len(query) > 0 {
		requestURL.RawQuery = query.Encode()
	}

	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "failed to encode session API request body", err)
		}
		payload = bytes.NewReader(raw)
	}

	request, err := http.NewRequestWithContext(ctx, method, requestURL.String(), payload)
	if err != nil {
		return nil, coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "failed to create session API request", err)
	}
	request.Header.Set("Accept", "application/json, text/plain, */*")
	request.Header.Set("AuthToken", strings.TrimSpace(source.AuthToken))
	request.Header.Set("appVersion", client.appVersion())
	request.Header.Set("Origin", "https://app.pumble.com")
	request.Header.Set("Referer", "https://app.pumble.com/")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return request, nil
}

func (client UploadClient) doJSON(request *http.Request, target any) error {
	response, err := client.httpClient().Do(request)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "session API request failed", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "session API returned a non-success status"),
			map[string]any{"status": response.StatusCode, "body": string(body)},
		)
	}
	if target == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "failed to decode session API response JSON", err)
	}
	return nil
}

func richTextBlocks(text string) []map[string]any {
	return []map[string]any{
		{
			"type": "rich_text",
			"elements": []map[string]any{
				{
					"type": "rich_text_section",
					"elements": []map[string]any{
						{"type": "text", "text": text},
					},
				},
			},
		},
	}
}

func applyOptionalAuthoredText(payload map[string]any, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	payload["text"] = text
	payload["blocks"] = richTextBlocks(text)
}

func localID() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")
}
