package sessionstore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/syndtr/goleveldb/leveldb"

	"github.com/ignat/pumble-cli/internal/core/files"
)

// DesktopResolver resolves desktop-app local session data from Electron stores.
type DesktopResolver struct {
	PathProvider pathProvider
}

// Resolve resolves one desktop-backed session source.
func (resolver DesktopResolver) Resolve(context.Context) (files.SessionSource, error) {
	pathProvider := resolver.PathProvider
	if pathProvider == nil {
		pathProvider = defaultPathProvider
	}
	sessionPaths, err := pathProvider()
	if err != nil {
		return files.SessionSource{}, err
	}

	state, err := loadElectronState(sessionPaths.DesktopLevelDBDir)
	if err != nil {
		return files.SessionSource{}, err
	}
	cookieHeader, err := loadSQLiteCookieHeader(sessionPaths.DesktopCookieDB, "files.pumble.com", "cookies")
	if err != nil {
		return files.SessionSource{}, err
	}

	source := files.SessionSource{
		Kind:         "desktop",
		StoreType:    "electron-leveldb",
		AuthToken:    strings.TrimSpace(mapString(state, "token")),
		CookieHeader: cookieHeader,
		WorkspaceID:  strings.TrimSpace(mapString(state, "id")),
	}
	claims := parseJWTClaims(source.AuthToken)
	if source.WorkspaceID == "" {
		source.WorkspaceID = strings.TrimSpace(mapString(claims, "workspace"))
	}
	source.WorkspaceUserID = strings.TrimSpace(mapString(claims, "workspaceUser"))
	if source.AuthToken == "" && source.CookieHeader == "" {
		return files.SessionSource{}, errors.New("desktop session stores did not contain auth token or cookies")
	}
	return source, nil
}

func loadElectronState(leveldbDir string) (map[string]any, error) {
	tmpDir, cleanup, err := copyLevelDBDir(leveldbDir)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	db, err := leveldb.OpenFile(tmpDir, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()

	iter := db.NewIterator(nil, nil)
	defer iter.Release()

	merged := make(map[string]any)
	for iter.Next() {
		key := string(iter.Key())
		if !strings.HasPrefix(key, "_https://app-desktop.pumble.com") {
			continue
		}
		if !strings.Contains(key, "persist:pmbl-root") && !strings.Contains(key, "wspace_") {
			continue
		}
		payload, err := decodeElectronValue(iter.Value())
		if err != nil {
			continue
		}
		for name, value := range payload {
			merged[name] = value
		}
	}
	if err := iter.Error(); err != nil {
		return nil, err
	}
	if len(merged) == 0 {
		return nil, errors.New("no desktop session state found")
	}
	return merged, nil
}

func copyLevelDBDir(dir string) (string, func(), error) {
	tempDir, err := os.MkdirTemp("", "pumble-cli-leveldb-*")
	if err != nil {
		return "", nil, err
	}
	target := filepath.Join(tempDir, "leveldb")
	if err := copyDir(dir, target); err != nil {
		_ = os.RemoveAll(tempDir)
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	return target, cleanup, nil
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(src, entry.Name())
		targetPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyDir(sourcePath, targetPath); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(sourcePath)
		if err != nil {
			return err
		}
		if err := os.WriteFile(targetPath, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func decodeElectronValue(raw []byte) (map[string]any, error) {
	if len(raw) <= 1 {
		return nil, errors.New("electron value is empty")
	}
	decoded := decodeUTF16LE(raw[1:])
	var payload map[string]any
	if err := json.Unmarshal([]byte(decoded), &payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func decodeUTF16LE(raw []byte) string {
	if len(raw)%2 == 1 {
		raw = raw[:len(raw)-1]
	}
	words := make([]uint16, 0, len(raw)/2)
	for index := 0; index+1 < len(raw); index += 2 {
		words = append(words, uint16(raw[index])|uint16(raw[index+1])<<8)
	}
	return string(utf16.Decode(words))
}

func mapString(source map[string]any, key string) string {
	if source == nil {
		return ""
	}
	value, ok := source[key]
	if !ok || value == nil {
		return ""
	}
	typed, ok := value.(string)
	if !ok {
		return ""
	}
	return typed
}
