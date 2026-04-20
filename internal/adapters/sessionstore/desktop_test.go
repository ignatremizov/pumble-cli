package sessionstore

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/syndtr/goleveldb/leveldb"

	"github.com/ignat/pumble-cli/internal/platform/paths"
)

func TestDesktopResolverReadsElectronStateAndCookies(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}

	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	token := fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	})
	payload := fixtureStatePayload(t, "desktop_state.json", token)
	if err := db.Put(
		[]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"),
		append([]byte{1}, encodeUTF16LE(`{"token":"`+token+`"}`)...),
		nil,
	); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put(
		[]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_123"),
		append([]byte{1}, encodeUTF16LE(payload)...),
		nil,
	); err != nil {
		t.Fatalf("db.Put() error = %v", err)
	}
	_ = db.Close()

	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{
		{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"},
	})

	resolver := DesktopResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				DesktopLevelDBDir: leveldbDir,
				DesktopCookieDB:   cookieDB,
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.Kind != "desktop" {
		t.Fatalf("source.Kind = %q, want %q", source.Kind, "desktop")
	}
	if source.StoreType != "electron-leveldb" {
		t.Fatalf("source.StoreType = %q, want %q", source.StoreType, "electron-leveldb")
	}
	if source.AuthToken != token {
		t.Fatalf("source.AuthToken = %q, want token", source.AuthToken)
	}
	if source.CookieHeader != "AuthToken=cookie-token" {
		t.Fatalf("source.CookieHeader = %q, want AuthToken cookie", source.CookieHeader)
	}
	if source.WorkspaceID != "ws_123" {
		t.Fatalf("source.WorkspaceID = %q, want %q", source.WorkspaceID, "ws_123")
	}
	if source.WorkspaceUserID != "wu_456" {
		t.Fatalf("source.WorkspaceUserID = %q, want %q", source.WorkspaceUserID, "wu_456")
	}
}

func TestDesktopResolverSupportsCookieOnlyDownloadSource(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{
		{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"},
	})

	resolver := DesktopResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				DesktopLevelDBDir: leveldbDir,
				DesktopCookieDB:   cookieDB,
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.CookieHeader != "AuthToken=cookie-token" {
		t.Fatalf("source.CookieHeader = %q, want cookie-only source", source.CookieHeader)
	}
	if source.AuthToken != "" {
		t.Fatalf("source.AuthToken = %q, want empty token", source.AuthToken)
	}
}

func TestDesktopResolverMatchesWorkspacePayloadToTokenClaims(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	token := fakeJWT(map[string]any{
		"workspace":     "ws_good",
		"workspaceUser": "wu_456",
	})
	rootPayload := `{"token":"` + token + `"}`
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"), append([]byte{1}, encodeUTF16LE(rootPayload)...), nil); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_bad"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_bad"}`)...), nil); err != nil {
		t.Fatalf("db.Put(bad workspace) error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_good"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_good"}`)...), nil); err != nil {
		t.Fatalf("db.Put(good workspace) error = %v", err)
	}
	_ = db.Close()
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"}})

	source, err := (DesktopResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{DesktopLevelDBDir: leveldbDir, DesktopCookieDB: cookieDB}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.WorkspaceID != "ws_good" {
		t.Fatalf("source.WorkspaceID = %q, want ws_good", source.WorkspaceID)
	}
}

func TestDesktopResolverDoesNotMergeUnmatchedWorkspacePayload(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	token := fakeJWT(map[string]any{
		"workspace":     "ws_good",
		"workspaceUser": "wu_456",
	})
	rootPayload := `{"token":"` + token + `"}`
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"), append([]byte{1}, encodeUTF16LE(rootPayload)...), nil); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_bad"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_bad","workspaceUserId":"wu_bad"}`)...), nil); err != nil {
		t.Fatalf("db.Put(bad workspace) error = %v", err)
	}
	_ = db.Close()
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"}})

	source, err := (DesktopResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{DesktopLevelDBDir: leveldbDir, DesktopCookieDB: cookieDB}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.WorkspaceID != "ws_good" {
		t.Fatalf("source.WorkspaceID = %q, want ws_good", source.WorkspaceID)
	}
	if source.WorkspaceUserID != "wu_456" {
		t.Fatalf("source.WorkspaceUserID = %q, want wu_456", source.WorkspaceUserID)
	}
}

func TestDesktopResolverDoesNotGuessWorkspacePayloadWithoutRootWorkspaceIdentity(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	rootPayload := `{"token":"` + fakeJWT(map[string]any{}) + `"}`
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"), append([]byte{1}, encodeUTF16LE(rootPayload)...), nil); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_one"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_one","workspaceUserId":"wu_one"}`)...), nil); err != nil {
		t.Fatalf("db.Put(ws_one) error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_two"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_two","workspaceUserId":"wu_two"}`)...), nil); err != nil {
		t.Fatalf("db.Put(ws_two) error = %v", err)
	}
	_ = db.Close()
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"}})

	source, err := (DesktopResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{DesktopLevelDBDir: leveldbDir, DesktopCookieDB: cookieDB}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.WorkspaceID != "" {
		t.Fatalf("source.WorkspaceID = %q, want empty when no root workspace identity exists", source.WorkspaceID)
	}
	if source.WorkspaceUserID != "" {
		t.Fatalf("source.WorkspaceUserID = %q, want empty when no root workspace identity exists", source.WorkspaceUserID)
	}
	if source.AuthToken == "" {
		t.Fatal("source.AuthToken = empty, want token preserved")
	}
	if source.CookieHeader != "AuthToken=cookie-token" {
		t.Fatalf("source.CookieHeader = %q, want cookie preserved", source.CookieHeader)
	}
}

func TestDesktopResolverPreservesRootTokenWhenWorkspacePayloadAlsoHasToken(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	rootToken := fakeJWT(map[string]any{
		"workspace":     "ws_good",
		"workspaceUser": "wu_root",
	})
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"), append([]byte{1}, encodeUTF16LE(`{"token":"`+rootToken+`"}`)...), nil); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_good"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_good","workspaceUserId":"wu_workspace","token":"stale-token"}`)...), nil); err != nil {
		t.Fatalf("db.Put(workspace) error = %v", err)
	}
	_ = db.Close()
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"}})

	source, err := (DesktopResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{DesktopLevelDBDir: leveldbDir, DesktopCookieDB: cookieDB}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.AuthToken != rootToken {
		t.Fatalf("source.AuthToken = %q, want root token preserved", source.AuthToken)
	}
	if source.WorkspaceUserID != "wu_root" {
		t.Fatalf("source.WorkspaceUserID = %q, want root claim preserved", source.WorkspaceUserID)
	}
}

func TestDesktopResolverUsesMatchedWorkspaceTokenWhenRootLacksUploadState(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	workspaceToken := fakeJWT(map[string]any{
		"workspace":     "ws_good",
		"workspaceUser": "wu_workspace",
	})
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_good"}`)...), nil); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_good"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_good","workspaceUserId":"wu_workspace","token":"`+workspaceToken+`"}`)...), nil); err != nil {
		t.Fatalf("db.Put(workspace) error = %v", err)
	}
	_ = db.Close()
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"}})

	source, err := (DesktopResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{DesktopLevelDBDir: leveldbDir, DesktopCookieDB: cookieDB}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.AuthToken != workspaceToken {
		t.Fatalf("source.AuthToken = %q, want workspace token", source.AuthToken)
	}
	if source.WorkspaceID != "ws_good" {
		t.Fatalf("source.WorkspaceID = %q, want ws_good", source.WorkspaceID)
	}
	if source.WorkspaceUserID != "wu_workspace" {
		t.Fatalf("source.WorkspaceUserID = %q, want wu_workspace", source.WorkspaceUserID)
	}
}

func TestDesktopResolverUsesSingleWorkspacePayloadWhenRootLacksWorkspaceIdentity(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"), append([]byte{1}, encodeUTF16LE(`{"ui":"state"}`)...), nil); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	workspaceToken := fakeJWT(map[string]any{
		"workspace":     "ws_only",
		"workspaceUser": "wu_only",
	})
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_only"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_only","workspaceUserId":"wu_only","token":"`+workspaceToken+`"}`)...), nil); err != nil {
		t.Fatalf("db.Put(workspace) error = %v", err)
	}
	_ = db.Close()
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"}})

	source, err := (DesktopResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{DesktopLevelDBDir: leveldbDir, DesktopCookieDB: cookieDB}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.AuthToken != workspaceToken {
		t.Fatalf("source.AuthToken = %q, want workspace token", source.AuthToken)
	}
	if source.WorkspaceID != "ws_only" {
		t.Fatalf("source.WorkspaceID = %q, want ws_only", source.WorkspaceID)
	}
	if source.WorkspaceUserID != "wu_only" {
		t.Fatalf("source.WorkspaceUserID = %q, want wu_only", source.WorkspaceUserID)
	}
}

func TestDesktopResolverUsesSingleWorkspaceIdentityAcrossDuplicatePayloads(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	cookieDB := filepath.Join(tempDir, "Cookies")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"), append([]byte{1}, encodeUTF16LE(`{"ui":"state"}`)...), nil); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	staleToken := fakeJWT(map[string]any{
		"workspace":     "ws_dup",
		"workspaceUser": "wu_stale",
	})
	freshToken := fakeJWT(map[string]any{
		"workspace":     "ws_dup",
		"workspaceUser": "wu_fresh",
	})
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_dup_old"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_dup","workspaceUserId":"wu_stale","token":"`+staleToken+`"}`)...), nil); err != nil {
		t.Fatalf("db.Put(workspace old) error = %v", err)
	}
	if err := db.Put([]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_dup_new"), append([]byte{1}, encodeUTF16LE(`{"id":"ws_dup","workspaceUserId":"wu_fresh","token":"`+freshToken+`","exchangeToken":"x"}`)...), nil); err != nil {
		t.Fatalf("db.Put(workspace new) error = %v", err)
	}
	_ = db.Close()
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"}})

	source, err := (DesktopResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{DesktopLevelDBDir: leveldbDir, DesktopCookieDB: cookieDB}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.AuthToken != freshToken {
		t.Fatalf("source.AuthToken = %q, want freshest duplicate workspace token", source.AuthToken)
	}
	if source.WorkspaceID != "ws_dup" {
		t.Fatalf("source.WorkspaceID = %q, want ws_dup", source.WorkspaceID)
	}
	if source.WorkspaceUserID != "wu_fresh" {
		t.Fatalf("source.WorkspaceUserID = %q, want wu_fresh", source.WorkspaceUserID)
	}
}

func TestLoadElectronStateFallsBackToCurrentBakWhenSnapshotCurrentIsStale(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	token := fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	})
	if err := db.Put(
		[]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"),
		append([]byte{1}, encodeUTF16LE(`{"token":"`+token+`"}`)...),
		nil,
	); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put(
		[]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_123"),
		append([]byte{1}, encodeUTF16LE(`{"id":"ws_123","workspaceUserId":"wu_456"}`)...),
		nil,
	); err != nil {
		t.Fatalf("db.Put(workspace) error = %v", err)
	}
	_ = db.Close()

	currentBakPath := filepath.Join(leveldbDir, "CURRENT.bak")
	currentBak, err := os.ReadFile(filepath.Join(leveldbDir, "CURRENT"))
	if err != nil {
		t.Fatalf("ReadFile(CURRENT) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(leveldbDir, "CURRENT"), []byte("MANIFEST-999999\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(CURRENT) error = %v", err)
	}
	if err := os.WriteFile(currentBakPath, currentBak, 0o600); err != nil {
		t.Fatalf("WriteFile(CURRENT.bak) error = %v", err)
	}

	state, err := loadElectronState(leveldbDir)
	if err != nil {
		t.Fatalf("loadElectronState() error = %v", err)
	}
	if mapString(state, "token") != token {
		t.Fatalf("state token = %q, want token", mapString(state, "token"))
	}
	if mapString(state, "id") != "ws_123" {
		t.Fatalf("state id = %q, want ws_123", mapString(state, "id"))
	}
}

func TestLoadElectronStateRecoversSnapshotWhenManifestReferencesMissingTables(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	leveldbDir := filepath.Join(tempDir, "leveldb")
	if err := os.MkdirAll(leveldbDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(leveldbDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(leveldbDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	token := fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	})
	if err := db.Put(
		[]byte("_https://app-desktop.pumble.com\x00\x01persist:pmbl-root"),
		append([]byte{1}, encodeUTF16LE(`{"token":"`+token+`"}`)...),
		nil,
	); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put(
		[]byte("_https://app-desktop.pumble.com\x00\x01wspace_ws_123"),
		append([]byte{1}, encodeUTF16LE(`{"id":"ws_123","workspaceUserId":"wu_456"}`)...),
		nil,
	); err != nil {
		t.Fatalf("db.Put(workspace) error = %v", err)
	}
	_ = db.Close()

	if err := os.WriteFile(filepath.Join(leveldbDir, "CURRENT"), []byte("MANIFEST-999999\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(CURRENT) error = %v", err)
	}

	state, err := loadElectronState(leveldbDir)
	if err != nil {
		t.Fatalf("loadElectronState() error = %v", err)
	}
	if mapString(state, "token") != token {
		t.Fatalf("state token = %q, want token", mapString(state, "token"))
	}
	if mapString(state, "id") != "ws_123" {
		t.Fatalf("state id = %q, want ws_123", mapString(state, "id"))
	}
}

type cookieRow struct {
	name       string
	value      string
	host       string
	path       string
	expiresUTC int64
}

func createCookieDB(t *testing.T, path string, table string, hostColumn string, rows []cookieRow) {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open(%s) error = %v", path, err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.Exec("create table " + table + " (name text, value text, " + hostColumn + " text, path text, expires_utc integer)"); err != nil {
		t.Fatalf("create table error = %v", err)
	}
	for _, row := range rows {
		if _, err := db.Exec(
			"insert into "+table+" (name, value, "+hostColumn+", path, expires_utc) values (?, ?, ?, ?, ?)",
			row.name,
			row.value,
			row.host,
			row.path,
			row.expiresUTC,
		); err != nil {
			t.Fatalf("insert cookie row error = %v", err)
		}
	}
}

func encodeUTF16LE(value string) []byte {
	runes := []rune(value)
	encoded := make([]byte, 0, len(runes)*2)
	for _, r := range runes {
		encoded = append(encoded, byte(r), byte(r>>8))
	}
	return encoded
}

func fakeJWT(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func fixtureStatePayload(t *testing.T, fixtureName string, token string) string {
	t.Helper()

	path := filepath.Join("..", "..", "..", "test", "fixtures", "sessionstore", fixtureName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	return strings.ReplaceAll(string(raw), "TOKEN_PLACEHOLDER", token)
}
