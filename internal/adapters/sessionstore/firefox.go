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

	state, stateErr := loadFirefoxState(statePath)
	cookies, cookieHeader, cookieErr := loadSQLiteCookies(cookiePath, "files.pumble.com", "moz_cookies")

	authToken := strings.TrimSpace(mapString(state, "token"))
	claims := parseJWTClaims(authToken)
	return finalizeSessionSource(files.SessionSource{
		Kind:            "browser",
		StoreType:       "firefox-local-storage",
		AuthToken:       authToken,
		CookieHeader:    strings.TrimSpace(cookieHeader),
		Cookies:         cookies,
		WorkspaceID:     firstNonEmpty(mapString(claims, "workspace"), mapString(state, "id")),
		WorkspaceUserID: firstNonEmpty(mapString(claims, "workspaceUser"), mapString(state, "workspaceUserId")),
	}, "firefox browser profile did not contain auth token or cookies", stateErr, cookieErr)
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

	payloads := make([]map[string]any, 0, 4)
	rootPayloads := make([]map[string]any, 0, 2)
	workspacePayloads := make([]map[string]any, 0, 4)
	if rows, err := db.Query(`select key, value from data`); err == nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var key string
			var raw []byte
			if err := rows.Scan(&key, &raw); err != nil {
				return nil, err
			}
			payload, err := decodeSnappyJSON(raw)
			if err != nil {
				continue
			}
			switch {
			case strings.Contains(key, "persist:pmbl-root"):
				rootPayloads = append(rootPayloads, payload)
			case strings.Contains(key, "wspace_"):
				workspacePayloads = append(workspacePayloads, payload)
			default:
				payloads = append(payloads, payload)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	} else {
		rows, err := db.Query(`select value from data`)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return nil, err
			}
			payload, err := decodeSnappyJSON(raw)
			if err != nil {
				continue
			}
			payloads = append(payloads, payload)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	for _, payload := range payloads {
		if strings.TrimSpace(mapString(payload, "token")) != "" {
			rootPayloads = append(rootPayloads, payload)
			continue
		}
		if strings.TrimSpace(mapString(payload, "id")) != "" {
			workspacePayloads = append(workspacePayloads, payload)
			continue
		}
		rootPayloads = append(rootPayloads, payload)
	}
	merged := selectSessionPayload(rootPayloads, workspacePayloads)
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
