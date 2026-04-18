package errors

import (
	stderrors "errors"
)

// Code is the machine-readable error code.
type Code string

const (
	// CodeCredentialMissing indicates that no usable credential source was available.
	CodeCredentialMissing Code = "credential_missing"
	// CodeCredentialStorage indicates that local credential storage failed validation.
	CodeCredentialStorage Code = "credential_storage_invalid"
	// CodeConfigInvalid indicates invalid local configuration data.
	CodeConfigInvalid Code = "config_invalid"
	// CodeTargetAmbiguous indicates that target resolution produced multiple matches.
	CodeTargetAmbiguous Code = "target_ambiguous"
	// CodeAliasInvalid indicates invalid alias catalog data.
	CodeAliasInvalid Code = "alias_invalid"
	// CodeCLIInvalid indicates invalid local CLI input or parser state.
	CodeCLIInvalid Code = "cli_invalid"
	// CodeRemoteFailure indicates a remote upstream or transfer failure.
	CodeRemoteFailure Code = "remote_failure"
)

// Stage identifies the failing workflow stage.
type Stage string

const (
	// StageConfig identifies configuration and CLI parser failures.
	StageConfig Stage = "config"
	// StageAuth identifies authentication and credential-selection failures.
	StageAuth Stage = "auth"
	// StageResolution identifies target and reference resolution failures.
	StageResolution Stage = "resolution"
	// StagePreview identifies preview-phase validation failures.
	StagePreview Stage = "preview"
	// StageRemote identifies remote addon API failures.
	StageRemote Stage = "remote"
	// StageDownload identifies download-phase failures.
	StageDownload Stage = "download"
	// StageUpload identifies upload-phase failures.
	StageUpload Stage = "upload"
	// StageLocalFS identifies local filesystem failures.
	StageLocalFS Stage = "local_fs"
)

// Error is the shared application error type.
type Error struct {
	Code    Code
	Stage   Stage
	Message string
	Details map[string]any
	Cause   error
}

// ErrorPayload is the JSON-safe projection of an application error.
type ErrorPayload struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Stage   string         `json:"stage"`
	Details map[string]any `json:"details,omitempty"`
}

func (err *Error) Error() string {
	if err == nil {
		return ""
	}
	return err.Message
}

// Unwrap returns the wrapped cause.
func (err *Error) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

// Payload projects the application error into the shared JSON payload.
func (err *Error) Payload() *ErrorPayload {
	if err == nil {
		return nil
	}
	return &ErrorPayload{
		Code:    string(err.Code),
		Message: err.Message,
		Stage:   string(err.Stage),
		Details: err.Details,
	}
}

// New constructs one application error.
func New(code Code, stage Stage, message string) *Error {
	return &Error{
		Code:    code,
		Stage:   stage,
		Message: message,
	}
}

// Wrap constructs one application error with a wrapped cause.
func Wrap(code Code, stage Stage, message string, cause error) *Error {
	return &Error{
		Code:    code,
		Stage:   stage,
		Message: message,
		Cause:   cause,
	}
}

// WithDetails attaches safe machine-readable details to an application error.
func WithDetails(err *Error, details map[string]any) *Error {
	if err == nil {
		return nil
	}
	err.Details = details
	return err
}

// ToError converts any error into the shared application error type.
func ToError(err error) *Error {
	if err == nil {
		return nil
	}
	var appErr *Error
	if stderrors.As(err, &appErr) {
		return appErr
	}
	return Wrap(CodeRemoteFailure, StageRemote, err.Error(), err)
}

// ExitCode maps one error to a stable CLI exit code.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var appErr *Error
	if !stderrors.As(err, &appErr) {
		return 1
	}

	switch appErr.Stage {
	case StageConfig:
		return 2
	case StageAuth:
		return 3
	case StageResolution, StagePreview:
		return 4
	case StageRemote, StageDownload, StageUpload:
		return 5
	case StageLocalFS:
		return 6
	default:
		return 1
	}
}

// As reports whether err can be assigned to target.
func As(err error, target any) bool {
	return stderrors.As(err, target)
}
