package files

import (
	"strconv"
	"strings"
	"time"
)

// InspectVisibleReferences shapes visible upstream file and attachment metadata
// into explicit file references for later download follow-up decisions.
func InspectVisibleReferences(fileEntries, attachmentEntries []map[string]any) []Reference {
	references := make([]Reference, 0, len(fileEntries)+len(attachmentEntries))
	for _, entry := range fileEntries {
		if reference, ok := shapeReference(entry); ok {
			references = append(references, reference)
		}
	}
	for _, entry := range attachmentEntries {
		if reference, ok := shapeReference(entry); ok {
			references = append(references, reference)
		}
	}

	ambiguousCounts := make(map[string]int)
	for _, reference := range references {
		if stableReferenceLocator(reference) {
			continue
		}
		if key := ambiguousReferenceKey(reference); key != "" {
			ambiguousCounts[key]++
		}
	}
	for index := range references {
		if stableReferenceLocator(references[index]) {
			continue
		}
		if key := ambiguousReferenceKey(references[index]); key != "" && ambiguousCounts[key] > 1 {
			references[index].LocatorState = "ambiguous"
		}
	}
	return references
}

func shapeReference(entry map[string]any) (Reference, bool) {
	if len(entry) == 0 {
		return Reference{}, false
	}

	reference := Reference{
		FileID:       firstNonEmpty(mapString(entry, "id"), mapString(entry, "fileId")),
		Name:         firstNonEmpty(mapString(entry, "name"), mapString(entry, "title")),
		MIMEType:     firstNonEmpty(mapString(entry, "mimeType"), mapString(entry, "mimetype"), mapString(entry, "filetype")),
		Path:         firstNonEmpty(mapString(entry, "path"), mapString(entry, "url"), mapString(entry, "downloadUrl")),
		Thumbnails:   extractThumbnailStrings(entry["thumbnails"]),
		CreatedAt:    parseFlexibleTimePtr(firstNonEmpty(mapString(entry, "createdAt"), mapString(entry, "timestamp"))),
		UpdatedAt:    parseFlexibleTimePtr(mapString(entry, "updatedAt")),
		LocatorState: "missing",
	}
	if reference.Path != "" || strings.TrimSpace(reference.FileID) != "" {
		reference.LocatorState = "present"
	}

	if reference.Name == "" && reference.FileID == "" && reference.Path == "" {
		return Reference{}, false
	}
	return reference, true
}

func stableReferenceLocator(reference Reference) bool {
	return strings.TrimSpace(reference.Path) != "" || strings.TrimSpace(reference.FileID) != ""
}

func ambiguousReferenceKey(reference Reference) string {
	parts := []string{
		strings.ToLower(strings.TrimSpace(reference.Name)),
		strings.TrimSpace(reference.MIMEType),
		renderTimeKey(reference.CreatedAt),
		renderTimeKey(reference.UpdatedAt),
		strings.Join(reference.Thumbnails, ","),
	}
	key := strings.Join(parts, "|")
	if strings.Trim(key, "|") == "" {
		return ""
	}
	return key
}

func renderTimeKey(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func extractThumbnailStrings(value any) []string {
	switch typed := value.(type) {
	case nil:
		return nil
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			switch nested := item.(type) {
			case string:
				nested = strings.TrimSpace(nested)
				if nested != "" {
					result = append(result, nested)
				}
			case map[string]any:
				if path := firstNonEmpty(mapString(nested, "path"), mapString(nested, "url"), mapString(nested, "fullPath")); path != "" {
					result = append(result, path)
				}
			}
		}
		return result
	default:
		return nil
	}
}

func parseFlexibleTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC()
	}
	if millis, err := strconv.ParseInt(value, 10, 64); err == nil && millis > 0 {
		return time.UnixMilli(millis).UTC()
	}
	return time.Time{}
}

func parseFlexibleTimePtr(value string) *time.Time {
	parsed := parseFlexibleTime(value)
	if parsed.IsZero() {
		return nil
	}
	return &parsed
}

func mapString(source map[string]any, key string) string {
	value, ok := source[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatInt(int64(typed), 10)
	case int64:
		return strconv.FormatInt(typed, 10)
	case int:
		return strconv.Itoa(typed)
	default:
		return ""
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
