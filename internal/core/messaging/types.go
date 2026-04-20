package messaging

import (
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// ReactionSummary is the shared visible reaction metadata shape.
type ReactionSummary struct {
	Emoji           string `json:"emoji"`
	Count           int    `json:"count"`
	ActorHasReacted *bool  `json:"actorHasReacted,omitempty"`
}

// InspectedMessage is the shared visibility-scoped message snapshot shape.
type InspectedMessage struct {
	Ref           targeting.MessageReference `json:"ref"`
	Text          string                     `json:"text"`
	AuthorDisplay string                     `json:"authorDisplay,omitempty"`
	Reactions     []ReactionSummary          `json:"reactions,omitempty"`
	Files         []files.Reference          `json:"files,omitempty"`
	FilesExposed  bool                       `json:"filesExposed,omitempty"`
	IsThreadRoot  bool                       `json:"isThreadRoot,omitempty"`
	ReplyCount    *int                       `json:"replyCount,omitempty"`
}
