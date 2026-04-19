package messaging

import (
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// PrepareAuthoredText validates one authored message body while preserving the original text.
func PrepareAuthoredText(text string, emptyMessage string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, emptyMessage)
	}
	return text, nil
}
