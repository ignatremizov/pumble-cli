package files

import "time"

// Reference is the shared visible file metadata shape.
type Reference struct {
	FileID       string     `json:"fileId,omitempty"`
	Name         string     `json:"name,omitempty"`
	MIMEType     string     `json:"mimeType,omitempty"`
	Path         string     `json:"path,omitempty"`
	Thumbnails   []string   `json:"thumbnails,omitempty"`
	CreatedAt    *time.Time `json:"createdAt,omitempty"`
	UpdatedAt    *time.Time `json:"updatedAt,omitempty"`
	LocatorState string     `json:"locatorState,omitempty"`
}
