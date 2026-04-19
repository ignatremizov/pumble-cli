package messaging

import (
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// PrepareAuthoredText validates one authored message body while preserving the
// original authored text exactly. It intentionally does not rewrite mentions,
// expand aliases, validate mention semantics, or guarantee any notification behavior.
func PrepareAuthoredText(text string, emptyMessage string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, emptyMessage)
	}
	return text, nil
}
