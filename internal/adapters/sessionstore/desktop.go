package sessionstore

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
	"golang.org/x/sys/unix"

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

	state, stateErr := loadElectronState(sessionPaths.DesktopLevelDBDir)
	cookies, cookieHeader, cookieErr := loadSQLiteCookies(sessionPaths.DesktopCookieDB, "files.pumble.com", "cookies")
	claims := parseJWTClaims(strings.TrimSpace(mapString(state, "token")))

	source := files.SessionSource{
		Kind:         "desktop",
		StoreType:    "electron-leveldb",
		AuthToken:    strings.TrimSpace(mapString(state, "token")),
		CookieHeader: strings.TrimSpace(cookieHeader),
		Cookies:      cookies,
		WorkspaceID:  strings.TrimSpace(mapString(claims, "workspace")),
	}
	if source.WorkspaceID == "" {
		source.WorkspaceID = strings.TrimSpace(mapString(state, "id"))
	}
	source.WorkspaceUserID = firstNonEmpty(mapString(claims, "workspaceUser"), mapString(state, "workspaceUserId"))
	return finalizeSessionSource(source, "desktop session stores did not contain auth token or cookies", stateErr, cookieErr)
}

func loadElectronState(leveldbDir string) (map[string]any, error) {
	if err := validateLevelDBDir(leveldbDir); err != nil {
		return nil, err
	}

	if db, err := leveldb.OpenFile(leveldbDir, &opt.Options{ReadOnly: true}); err == nil {
		defer func() { _ = db.Close() }()
		state, readErr := readElectronState(db)
		if readErr == nil {
			return state, nil
		}
	}

	tmpDir, cleanup, err := copyLevelDBDir(leveldbDir)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	db, err := leveldb.OpenFile(tmpDir, nil)
	if err != nil {
		db, err = openLevelDBSnapshot(tmpDir, err)
		if err != nil {
			recoveredDB, recoverErr := leveldb.RecoverFile(tmpDir, nil)
			if recoverErr != nil {
				return nil, err
			}
			defer func() { _ = recoveredDB.Close() }()
			return readElectronState(recoveredDB)
		}
	}
	defer func() { _ = db.Close() }()

	state, readErr := readElectronState(db)
	if readErr == nil {
		return state, nil
	}

	recoveredDB, recoverErr := leveldb.RecoverFile(tmpDir, nil)
	if recoverErr != nil {
		return nil, readErr
	}
	defer func() { _ = recoveredDB.Close() }()
	return readElectronState(recoveredDB)
}

func readElectronState(db *leveldb.DB) (map[string]any, error) {
	if db == nil {
		return nil, errors.New("desktop session database is required")
	}

	iter := db.NewIterator(nil, nil)
	defer iter.Release()

	rootPayloads := make([]map[string]any, 0, 2)
	workspacePayloads := make([]map[string]any, 0, 4)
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
		switch {
		case strings.Contains(key, "persist:pmbl-root"):
			rootPayloads = append(rootPayloads, payload)
		case strings.Contains(key, "wspace_"):
			workspacePayloads = append(workspacePayloads, payload)
		}
	}
	if err := iter.Error(); err != nil {
		return nil, err
	}
	merged := selectSessionPayload(rootPayloads, workspacePayloads)
	if len(merged) == 0 {
		return nil, errors.New("no desktop session state found")
	}
	return merged, nil
}

func openLevelDBSnapshot(dir string, openErr error) (*leveldb.DB, error) {
	if openErr == nil {
		return leveldb.OpenFile(dir, nil)
	}
	if !strings.Contains(strings.ToLower(strings.TrimSpace(openErr.Error())), "file missing") {
		return nil, openErr
	}
	currentBakPath := filepath.Join(dir, "CURRENT.bak")
	currentPath := filepath.Join(dir, "CURRENT")
	currentBak, err := os.ReadFile(currentBakPath)
	if err != nil {
		return nil, openErr
	}
	if err := os.WriteFile(currentPath, currentBak, 0o600); err != nil {
		return nil, openErr
	}
	db, err := leveldb.OpenFile(dir, nil)
	if err != nil {
		return nil, openErr
	}
	return db, nil
}

func copyLevelDBDir(dir string) (string, func(), error) {
	if err := validateLevelDBDir(dir); err != nil {
		return "", nil, err
	}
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

func validateLevelDBDir(dir string) error {
	if err := rejectSymlinkedAncestors(dir); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("desktop session store root must be a real directory")
	}
	return nil
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	fd, err := unix.Open(src, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	sourceDir := os.NewFile(uintptr(fd), src)
	defer func() { _ = sourceDir.Close() }()
	if info, err := sourceDir.Stat(); err != nil {
		return err
	} else if !info.IsDir() {
		return errors.New("desktop session store root must remain a directory")
	}
	entries, err := sourceDir.ReadDir(-1)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(src, entry.Name())
		targetPath := filepath.Join(dst, entry.Name())
		info, err := os.Lstat(sourcePath)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("desktop session store must not contain symlinks")
		}
		if info.IsDir() {
			if err := copyDir(sourcePath, targetPath); err != nil {
				return err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return errors.New("desktop session store must contain only regular files")
		}
		fd, err := unix.Open(sourcePath, unix.O_RDONLY|unix.O_NOFOLLOW, 0)
		if err != nil {
			return err
		}
		var stat unix.Stat_t
		if err := unix.Fstat(fd, &stat); err != nil {
			_ = unix.Close(fd)
			return err
		}
		if stat.Mode&unix.S_IFMT != unix.S_IFREG {
			_ = unix.Close(fd)
			return errors.New("desktop session store must contain only regular files")
		}
		source := os.NewFile(uintptr(fd), sourcePath)
		destination, err := os.OpenFile(targetPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			_ = source.Close()
			return err
		}
		if _, err := io.Copy(destination, source); err != nil {
			_ = source.Close()
			_ = destination.Close()
			return err
		}
		if err := source.Close(); err != nil {
			_ = destination.Close()
			return err
		}
		if err := destination.Close(); err != nil {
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

func finalizeSessionSource(source files.SessionSource, message string, errs ...error) (files.SessionSource, error) {
	if strings.TrimSpace(source.AuthToken) != "" || strings.TrimSpace(source.CookieHeader) != "" {
		return source, nil
	}

	failures := make([]string, 0, len(errs))
	for _, err := range errs {
		if err == nil {
			continue
		}
		failures = append(failures, err.Error())
	}
	if len(failures) == 0 {
		return files.SessionSource{}, errors.New(message)
	}
	return files.SessionSource{}, errors.New(message + ": " + strings.Join(failures, "; "))
}

func selectSessionPayload(rootPayloads, workspacePayloads []map[string]any) map[string]any {
	root := bestPayload(rootPayloads)
	if len(root) == 0 {
		return map[string]any{}
	}
	workspace := matchingWorkspacePayload(root, workspacePayloads)
	merged := cloneMap(root)
	for _, key := range []string{"id", "workspaceUserId"} {
		if value, ok := workspace[key]; ok {
			merged[key] = value
		}
	}
	for _, key := range []string{"token", "exchangeToken", "filesToken", "refreshToken", "cakeAccessToken"} {
		if strings.TrimSpace(mapString(merged, key)) != "" {
			continue
		}
		if value, ok := workspace[key]; ok {
			merged[key] = value
		}
	}
	return merged
}

func bestPayload(payloads []map[string]any) map[string]any {
	var selected map[string]any
	bestScore := -1
	for _, payload := range payloads {
		score := payloadScore(payload)
		if score > bestScore {
			selected = payload
			bestScore = score
		}
	}
	return cloneMap(selected)
}

func matchingWorkspacePayload(root map[string]any, payloads []map[string]any) map[string]any {
	if len(payloads) == 0 {
		return nil
	}
	rootClaims := parseJWTClaims(strings.TrimSpace(mapString(root, "token")))
	rootWorkspaceID := strings.TrimSpace(mapString(rootClaims, "workspace"))
	if rootWorkspaceID == "" {
		rootWorkspaceID = strings.TrimSpace(mapString(root, "id"))
	}
	if rootWorkspaceID != "" {
		for _, payload := range payloads {
			if strings.TrimSpace(mapString(payload, "id")) == rootWorkspaceID {
				return cloneMap(payload)
			}
		}
		return nil
	}
	uniqueByID := make(map[string][]map[string]any, len(payloads))
	for _, payload := range payloads {
		workspaceID := strings.TrimSpace(mapString(payload, "id"))
		if workspaceID == "" {
			continue
		}
		uniqueByID[workspaceID] = append(uniqueByID[workspaceID], payload)
	}
	if len(uniqueByID) == 1 {
		for _, matches := range uniqueByID {
			return bestPayload(matches)
		}
	}
	return nil
}

func payloadScore(payload map[string]any) int {
	score := 0
	if strings.TrimSpace(mapString(payload, "token")) != "" {
		score += 4
	}
	if strings.TrimSpace(mapString(payload, "id")) != "" {
		score += 2
	}
	claims := parseJWTClaims(strings.TrimSpace(mapString(payload, "token")))
	if strings.TrimSpace(mapString(claims, "workspaceUser")) != "" {
		score++
	}
	return score
}

func cloneMap(input map[string]any) map[string]any {
	if len(input) == 0 {
		return map[string]any{}
	}
	cloned := make(map[string]any, len(input))
	for key, value := range input {
		cloned[key] = value
	}
	return cloned
}
