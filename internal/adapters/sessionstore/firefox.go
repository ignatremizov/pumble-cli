package sessionstore

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/files"
)

func resolveFirefoxProfile(profile string) (files.SessionSource, error) {
	statePath := filepath.Join(profile, "storage", "default", "https+++app.pumble.com", "ls", "data.sqlite")
	cookiePath := filepath.Join(profile, "cookies.sqlite")

	state, err := loadFirefoxState(statePath)
	if err != nil {
		return files.SessionSource{}, err
	}
	cookieHeader, err := loadSQLiteCookieHeader(cookiePath, "files.pumble.com", "moz_cookies")
	if err != nil {
		return files.SessionSource{}, err
	}

	authToken := strings.TrimSpace(mapString(state, "token"))
	claims := parseJWTClaims(authToken)
	return files.SessionSource{
		Kind:            "browser",
		StoreType:       "firefox-local-storage",
		AuthToken:       authToken,
		CookieHeader:    cookieHeader,
		WorkspaceID:     firstNonEmpty(mapString(state, "id"), mapString(claims, "workspace")),
		WorkspaceUserID: strings.TrimSpace(mapString(claims, "workspaceUser")),
	}, nil
}

func loadFirefoxState(dbPath string) (map[string]any, error) {
	tmpDB, cleanup, err := copyToTemp(dbPath)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	db, err := sql.Open("sqlite", tmpDB)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()

	rows, err := db.Query(`select value from data`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	merged := make(map[string]any)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		payload, err := decodeSnappyJSON(raw)
		if err != nil {
			continue
		}
		for name, value := range payload {
			merged[name] = value
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(merged) == 0 {
		return nil, errors.New("no Firefox local-storage session state found")
	}
	return merged, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}
