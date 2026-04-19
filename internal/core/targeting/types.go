package targeting

import "time"

// TargetKind identifies the canonical entity type selected by resolution.
type TargetKind string

const (
	// TargetUser identifies a user target.
	TargetUser TargetKind = "user"
	// TargetChannel identifies a channel target.
	TargetChannel TargetKind = "channel"
	// TargetDM identifies a one-to-one direct-message target.
	TargetDM TargetKind = "dm"
	// TargetDMGroup identifies a multi-user direct-message target.
	TargetDMGroup TargetKind = "dm_group"
)

// ResolutionSource identifies how a target was selected.
type ResolutionSource string

const (
	// SourceCanonical identifies direct canonical parsing.
	SourceCanonical ResolutionSource = "canonical"
	// SourceAlias identifies local alias-based resolution.
	SourceAlias ResolutionSource = "alias"
	// SourceLookup identifies lookup-based resolution.
	SourceLookup ResolutionSource = "lookup"
	// SourceExplicit identifies explicit message-reference style resolution.
	SourceExplicit ResolutionSource = "explicit"
)

// ResolutionStatus describes the safe outcome of a resolution attempt.
type ResolutionStatus string

const (
	// StatusResolved indicates one successful resolution result.
	StatusResolved ResolutionStatus = "resolved"
	// StatusAmbiguous indicates multiple possible matches.
	StatusAmbiguous ResolutionStatus = "ambiguous"
	// StatusNotFound indicates no match was found.
	StatusNotFound ResolutionStatus = "not_found"
	// StatusInvalid indicates invalid user input.
	StatusInvalid ResolutionStatus = "invalid"
	// StatusInaccessible indicates a known-but-inaccessible target.
	StatusInaccessible ResolutionStatus = "inaccessible"
)

// ParticipantRef identifies one visible participant in a direct-message result.
type ParticipantRef struct {
	UserID      string `json:"userId,omitempty"`
	Email       string `json:"email,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	IsSelf      bool   `json:"isSelf,omitempty"`
}

// ResolvedTarget stores a canonical target selected by resolution.
type ResolvedTarget struct {
	Kind           TargetKind       `json:"kind"`
	WorkspaceID    string           `json:"workspaceId,omitempty"`
	UserID         string           `json:"userId,omitempty"`
	Email          string           `json:"email,omitempty"`
	ChannelID      string           `json:"channelId,omitempty"`
	ChannelName    string           `json:"channelName,omitempty"`
	ConversationID string           `json:"conversationId,omitempty"`
	Participants   []ParticipantRef `json:"participants,omitempty"`
	DisplayLabel   string           `json:"displayLabel,omitempty"`
}

// MessageReference identifies one explicit actionable message.
type MessageReference struct {
	MessageID           string     `json:"messageId"`
	ConversationKind    string     `json:"conversationKind"`
	ChannelID           string     `json:"channelId,omitempty"`
	ChannelName         string     `json:"channelName,omitempty"`
	ThreadRootMessageID string     `json:"threadRootMessageId,omitempty"`
	AuthorUserID        string     `json:"authorUserId,omitempty"`
	SentAt              *time.Time `json:"sentAt,omitempty"`
}

// ResolutionResult captures the result of turning user input into a canonical target.
type ResolutionResult struct {
	Input            string            `json:"input"`
	InputKind        string            `json:"inputKind,omitempty"`
	SelectedInput    string            `json:"selectedInput,omitempty"`
	ResolutionSource ResolutionSource  `json:"resolutionSource,omitempty"`
	Status           ResolutionStatus  `json:"status"`
	Matches          []ResolvedTarget  `json:"matches,omitempty"`
	Selected         ResolvedTarget    `json:"selected,omitempty"`
	MessageRef       *MessageReference `json:"messageRef,omitempty"`
}
