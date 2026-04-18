package alias

import (
	"strings"
	"unicode"
)

// NormalizeAliasKey trims surrounding whitespace and lowercases the alias key.
func NormalizeAliasKey(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// DeriveShorthandKeys returns deterministic shorthand keys for one alias entry.
func DeriveShorthandKeys(kind Kind, displayName string) []string {
	if kind != KindUser {
		return nil
	}

	trimmed := strings.TrimSpace(displayName)
	if trimmed == "" {
		return nil
	}

	fields := strings.FieldsFunc(trimmed, func(r rune) bool {
		return unicode.IsSpace(r) || r == '-' || r == '_'
	})
	if len(fields) == 0 {
		return nil
	}

	first := NormalizeAliasKey(fields[0])
	if first == "" {
		return nil
	}

	return []string{first}
}
