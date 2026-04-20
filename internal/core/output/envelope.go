package output

import (
	"encoding/json"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// Mode identifies the command execution mode reflected in output.
type Mode string

const (
	// ModeInspect identifies non-mutating inspection and placeholder command output.
	ModeInspect Mode = "inspect"
	// ModePreview identifies preview-mode mutation output.
	ModePreview Mode = "preview"
	// ModeLive identifies live mutation output.
	ModeLive Mode = "live"
	// ModeValidate identifies validation-only output.
	ModeValidate Mode = "validate"
)

// SessionSource describes the active session-backed file-transfer source.
type SessionSource struct {
	Kind      string `json:"kind"`
	StoreType string `json:"storeType"`
}

// Envelope is the shared top-level JSON contract for CLI results.
type Envelope struct {
	OK               bool                     `json:"ok"`
	Command          string                   `json:"command"`
	Mode             Mode                     `json:"mode"`
	CredentialSource *string                  `json:"credentialSource"`
	SessionSource    *SessionSource           `json:"sessionSource"`
	Data             any                      `json:"data"`
	Error            *coreerrors.ErrorPayload `json:"error,omitempty"`
}

// SuccessEnvelope builds a success response.
func SuccessEnvelope(command string, mode Mode, credentialSource *string, sessionSource *SessionSource, data any) Envelope {
	return Envelope{
		OK:               true,
		Command:          command,
		Mode:             mode,
		CredentialSource: credentialSource,
		SessionSource:    sessionSource,
		Data:             data,
		Error:            nil,
	}
}

// FailureEnvelope builds a failure response from one application error.
func FailureEnvelope(command string, mode Mode, credentialSource *string, sessionSource *SessionSource, err error) Envelope {
	appErr := coreerrors.ToError(err)
	return Envelope{
		OK:               false,
		Command:          command,
		Mode:             mode,
		CredentialSource: credentialSource,
		SessionSource:    sessionSource,
		Data:             nil,
		Error:            appErr.Payload(),
	}
}

// MarshalJSONBytes serializes the shared envelope contract.
func MarshalJSONBytes(envelope Envelope) ([]byte, error) {
	return json.MarshalIndent(envelope, "", "  ")
}

// CredentialSourceValue returns a stable pointer for the shared JSON envelope.
func CredentialSourceValue(source string) *string {
	if source == "" {
		return nil
	}
	value := source
	return &value
}
