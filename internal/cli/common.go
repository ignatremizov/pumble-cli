package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
)

type commandError struct {
	err              error
	mode             output.Mode
	credentialSource *string
	sessionSource    *output.SessionSource
}

func (err *commandError) Error() string {
	if err == nil || err.err == nil {
		return ""
	}
	return err.err.Error()
}

func (err *commandError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.err
}

// IOStreams groups command input and output streams.
type IOStreams struct {
	In     io.Reader
	Out    io.Writer
	ErrOut io.Writer
}

// StandardIO returns the process standard streams.
func StandardIO() IOStreams {
	return IOStreams{
		In:     os.Stdin,
		Out:    os.Stdout,
		ErrOut: os.Stderr,
	}
}

// GlobalOptions captures persistent flags shared across the command tree.
type GlobalOptions struct {
	JSON           bool
	Preview        bool
	Help           bool
	ConfigDir      string
	APIKey         string
	APIKeyProvided bool
	RawArgs        []string
}

type handledCommandError struct{}

func (handledCommandError) Error() string {
	return "command handled"
}

type outputWriteError struct {
	err error
}

func (err outputWriteError) Error() string {
	if err.err == nil {
		return ""
	}
	return err.err.Error()
}

func (err outputWriteError) Unwrap() error {
	return err.err
}

// CommandContext carries shared execution state for command handlers.
type CommandContext struct {
	Context context.Context
	Streams IOStreams
	Options *GlobalOptions
}

func writeError(streams IOStreams, command string, modeHint output.Mode, err error, jsonMode bool) {
	if err == nil {
		return
	}

	mode := modeHint
	var credentialSource *string
	var sessionSource *output.SessionSource
	var routedErr *commandError
	if coreerrors.As(err, &routedErr) {
		if routedErr.mode != "" {
			mode = routedErr.mode
		}
		credentialSource = routedErr.credentialSource
		sessionSource = routedErr.sessionSource
		err = routedErr.err
	}

	if jsonMode {
		envelope := output.FailureEnvelope(command, mode, credentialSource, sessionSource, classifyCLIError(err))
		raw, marshalErr := output.MarshalJSONBytes(envelope)
		if marshalErr == nil {
			if _, writeErr := streams.Out.Write(append(raw, '\n')); writeErr == nil {
				return
			}
		}
	}

	var appErr *coreerrors.Error
	if coreerrors.As(err, &appErr) {
		_, _ = fmt.Fprintln(streams.ErrOut, appErr.Message)
		return
	}

	_, _ = fmt.Fprintln(streams.ErrOut, err.Error())
}

func classifyCLIError(err error) error {
	if err == nil {
		return nil
	}

	var routedErr *commandError
	if coreerrors.As(err, &routedErr) && routedErr != nil {
		err = routedErr.err
	}

	var appErr *coreerrors.Error
	if coreerrors.As(err, &appErr) {
		return err
	}
	var writeErr outputWriteError
	if errors.As(err, &writeErr) {
		return writeErr.err
	}

	message := strings.TrimSpace(err.Error())
	if message == "" {
		message = "CLI input is invalid"
	}

	return coreerrors.WithDetails(
		coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, message, err),
		map[string]any{"source": "cli"},
	)
}

func commandFailure(err error, mode output.Mode, credentialSource *string) error {
	return commandFailureWithSession(err, mode, credentialSource, nil)
}

func commandFailureWithSession(err error, mode output.Mode, credentialSource *string, sessionSource *output.SessionSource) error {
	if err == nil {
		return nil
	}
	var routedErr *commandError
	if coreerrors.As(err, &routedErr) && routedErr != nil {
		if credentialSource == nil {
			credentialSource = routedErr.credentialSource
		}
		if sessionSource == nil {
			sessionSource = routedErr.sessionSource
		}
		if mode == "" {
			mode = routedErr.mode
		}
		err = routedErr.err
	}
	return &commandError{
		err:              err,
		mode:             mode,
		credentialSource: credentialSource,
		sessionSource:    sessionSource,
	}
}

func writeCommandSuccess(streams IOStreams, jsonMode bool, command string, mode output.Mode, credentialSource *string, value any) error {
	if jsonMode {
		envelope := output.SuccessEnvelope(command, mode, credentialSource, nil, value)
		raw, err := output.MarshalJSONBytes(envelope)
		if err != nil {
			return err
		}
		_, err = streams.Out.Write(append(raw, '\n'))
		if err != nil {
			return outputWriteError{err: err}
		}
		return nil
	}

	renderer := output.DefaultHumanRenderer{}
	return renderer.Render(streams.Out, value)
}
