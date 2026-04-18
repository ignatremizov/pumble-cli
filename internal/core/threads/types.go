package threads

import "github.com/ignat/pumble-cli/internal/core/messaging"

// View is the shared thread inspection response shape.
type View struct {
	Root            messaging.InspectedMessage   `json:"root"`
	Replies         []messaging.InspectedMessage `json:"replies"`
	VisibilityScope string                       `json:"visibilityScope"`
}
