package messaging

import (
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/reactions"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// InspectedMessage is the shared visibility-scoped message snapshot shape.
type InspectedMessage struct {
	Ref           targeting.MessageReference `json:"ref"`
	Text          string                     `json:"text"`
	AuthorDisplay string                     `json:"authorDisplay,omitempty"`
	Reactions     []reactions.Summary        `json:"reactions,omitempty"`
	Files         []files.Reference          `json:"files,omitempty"`
	IsThreadRoot  bool                       `json:"isThreadRoot,omitempty"`
	ReplyCount    *int                       `json:"replyCount,omitempty"`
}
