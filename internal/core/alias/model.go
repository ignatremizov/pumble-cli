package alias

import "time"

// Kind identifies the supported alias target types.
type Kind string

const (
	// KindUser identifies a user-target alias.
	KindUser Kind = "user"
	// KindChannel identifies a channel-target alias.
	KindChannel Kind = "channel"
)

// Entry stores one local alias binding for a canonical user or channel target.
type Entry struct {
	Alias                string    `json:"alias"`
	NormalizedAlias      string    `json:"normalizedAlias"`
	Kind                 Kind      `json:"kind"`
	CanonicalUserID      string    `json:"canonicalUserID,omitempty"`
	CanonicalEmail       string    `json:"canonicalEmail,omitempty"`
	CanonicalChannelID   string    `json:"canonicalChannelID,omitempty"`
	CanonicalChannelName string    `json:"canonicalChannelName,omitempty"`
	DisplayName          string    `json:"displayName,omitempty"`
	ShorthandKeys        []string  `json:"shorthandKeys,omitempty"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

// Catalog is the persisted alias collection.
type Catalog struct {
	Entries []Entry `json:"entries"`
}
