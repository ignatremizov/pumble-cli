package messaging_test

import (
	"testing"

	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/output"
)

func TestMutationModeMapsPreviewAndLive(t *testing.T) {
	t.Parallel()

	if got := messaging.MutationMode(true); got != output.ModePreview {
		t.Fatalf("MutationMode(true) = %q, want %q", got, output.ModePreview)
	}
	if got := messaging.MutationMode(false); got != output.ModeLive {
		t.Fatalf("MutationMode(false) = %q, want %q", got, output.ModeLive)
	}
}
