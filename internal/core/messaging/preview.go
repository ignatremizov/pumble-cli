package messaging

import "github.com/ignat/pumble-cli/internal/core/output"

// MutationMode returns the shared output mode for one preview/live mutation flow.
func MutationMode(preview bool) output.Mode {
	if preview {
		return output.ModePreview
	}
	return output.ModeLive
}

func mutationActionLabel(preview bool, liveAction string) string {
	if preview {
		return "Preview"
	}
	return liveAction
}
