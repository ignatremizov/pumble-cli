package reactions

// Summary is the shared visible reaction metadata shape.
type Summary struct {
	Emoji           string `json:"emoji"`
	Count           int    `json:"count"`
	ActorHasReacted *bool  `json:"actorHasReacted,omitempty"`
}
