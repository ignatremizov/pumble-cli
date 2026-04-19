package messaging_test

import (
	"testing"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
)

func TestPrepareAuthoredTextPreservesOriginalBody(t *testing.T) {
	t.Parallel()

	text, err := messaging.PrepareAuthoredText("  hi @ann  ", "message text is required")
	if err != nil {
		t.Fatalf("PrepareAuthoredText() error = %v", err)
	}
	if text != "  hi @ann  " {
		t.Fatalf("text = %q, want authored whitespace preserved", text)
	}
}

func TestPrepareAuthoredTextRejectsBlankBody(t *testing.T) {
	t.Parallel()

	_, err := messaging.PrepareAuthoredText(" \n\t ", "reply text is required")
	if err == nil {
		t.Fatal("PrepareAuthoredText() error = nil, want validation failure")
	}

	appErr := assertAppError(t, err, coreerrors.CodeCLIInvalid, coreerrors.StageConfig)
	if appErr.Message != "reply text is required" {
		t.Fatalf("message = %q, want %q", appErr.Message, "reply text is required")
	}
}
