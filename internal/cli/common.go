package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
)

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
	JSON      bool
	Preview   bool
	ConfigDir string
	APIKey    string
}

// CommandContext carries shared execution state for command handlers.
type CommandContext struct {
	Context context.Context
	Streams IOStreams
	Options *GlobalOptions
}

func writeError(streams IOStreams, command string, err error, jsonMode bool) {
	if err == nil {
		return
	}

	if jsonMode {
		envelope := output.FailureEnvelope(command, output.ModeInspect, nil, nil, classifyCLIError(err))
		raw, marshalErr := output.MarshalJSONBytes(envelope)
		if marshalErr == nil {
			_, _ = streams.Out.Write(append(raw, '\n'))
			return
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

	var appErr *coreerrors.Error
	if coreerrors.As(err, &appErr) {
		return err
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
