package sessionstore

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang/snappy"
	"github.com/syndtr/goleveldb/leveldb"
	_ "modernc.org/sqlite"

	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/platform/paths"
)

func TestBrowserResolverReadsFirefoxStateAndCookies(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "firefox.default")
	storageDir := filepath.Join(profileDir, "storage", "default", "https+++app.pumble.com", "ls")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(storageDir) error = %v", err)
	}

	stateDB := filepath.Join(storageDir, "data.sqlite")
	state, err := sql.Open("sqlite", stateDB)
	if err != nil {
		t.Fatalf("sql.Open(stateDB) error = %v", err)
	}
	if _, err := state.Exec("create table data (value blob)"); err != nil {
		t.Fatalf("create table data error = %v", err)
	}
	token := fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	})
	payload := fixtureStatePayload(t, "browser_state.json", token)
	encoded := snappy.Encode(nil, []byte(payload))
	if _, err := state.Exec("insert into data (value) values (?)", encoded); err != nil {
		t.Fatalf("insert state error = %v", err)
	}
	_ = state.Close()

	cookieDB := filepath.Join(profileDir, "cookies.sqlite")
	createCookieDB(t, cookieDB, "moz_cookies", "host", []cookieRow{
		{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"},
	})

	resolver := BrowserResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				FirefoxProfilesRootDirCandidates: []string{rootDir},
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.Kind != "browser" {
		t.Fatalf("source.Kind = %q, want %q", source.Kind, "browser")
	}
	if source.StoreType != "firefox-local-storage" {
		t.Fatalf("source.StoreType = %q, want %q", source.StoreType, "firefox-local-storage")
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

func TestBrowserResolverFallsBackToChromiumStateAndCookies(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "chromium", "Default")
	stateDir := filepath.Join(profileDir, "Local Storage", "leveldb")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(stateDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(stateDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	payload := `{"id":"ws_123","token":"` + fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	}) + `"}`
	value := append([]byte{1}, encodeUTF16LEBrowser(payload)...)
	if err := db.Put([]byte("_https://app.pumble.com\x00\x01persist:pmbl-root"), value, nil); err != nil {
		t.Fatalf("db.Put() error = %v", err)
	}
	_ = db.Close()

	cookieDB := filepath.Join(profileDir, "Cookies")
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{
		{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"},
	})

	resolver := BrowserResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				ChromiumCookieDBCandidates: []string{cookieDB},
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.StoreType != "chromium-leveldb" {
		t.Fatalf("source.StoreType = %q, want chromium-leveldb", source.StoreType)
	}
	if source.CookieHeader != "AuthToken=cookie-token" {
		t.Fatalf("source.CookieHeader = %q, want Chromium cookie auth", source.CookieHeader)
	}
	if source.WorkspaceUserID != "wu_456" {
		t.Fatalf("source.WorkspaceUserID = %q, want wu_456", source.WorkspaceUserID)
	}
}

func TestBrowserResolverAcceptsDottedParentDomainCookiesForFilesHost(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "chromium", "Default")
	stateDir := filepath.Join(profileDir, "Local Storage", "leveldb")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(stateDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(stateDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	payload := `{"id":"ws_123","token":"` + fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	}) + `"}`
	value := append([]byte{1}, encodeUTF16LEBrowser(payload)...)
	if err := db.Put([]byte("_https://app.pumble.com\x00\x01persist:pmbl-root"), value, nil); err != nil {
		t.Fatalf("db.Put() error = %v", err)
	}
	_ = db.Close()

	cookieDB := filepath.Join(profileDir, "Cookies")
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{
		{name: "AuthToken", value: "cookie-token", host: ".pumble.com"},
	})

	resolver := BrowserResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				ChromiumCookieDBCandidates: []string{cookieDB},
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.CookieHeader != "AuthToken=cookie-token" {
		t.Fatalf("source.CookieHeader = %q, want parent-domain cookie auth", source.CookieHeader)
	}
}

func TestBrowserResolverRejectsBareParentHostCookiesForFilesHost(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "chromium", "Default")
	stateDir := filepath.Join(profileDir, "Local Storage", "leveldb")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(stateDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(stateDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	payload := `{"id":"ws_123","token":"` + fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	}) + `"}`
	value := append([]byte{1}, encodeUTF16LEBrowser(payload)...)
	if err := db.Put([]byte("_https://app.pumble.com\x00\x01persist:pmbl-root"), value, nil); err != nil {
		t.Fatalf("db.Put() error = %v", err)
	}
	_ = db.Close()

	cookieDB := filepath.Join(profileDir, "Cookies")
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{
		{name: "AuthToken", value: "cookie-token", host: "pumble.com"},
	})

	resolver := BrowserResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				ChromiumCookieDBCandidates: []string{cookieDB},
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.CookieHeader != "" {
		t.Fatalf("source.CookieHeader = %q, want empty when only bare parent cookie is available", source.CookieHeader)
	}
}

func TestBrowserResolverFindsNonDefaultChromiumProfile(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "chromium", "Profile 1")
	stateDir := filepath.Join(profileDir, "Local Storage", "leveldb")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(stateDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(stateDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	payload := `{"id":"ws_123","token":"` + fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	}) + `"}`
	value := append([]byte{1}, encodeUTF16LEBrowser(payload)...)
	if err := db.Put([]byte("_https://app.pumble.com\x00\x01persist:pmbl-root"), value, nil); err != nil {
		t.Fatalf("db.Put() error = %v", err)
	}
	_ = db.Close()
	cookieDB := filepath.Join(profileDir, "Cookies")
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{
		{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"},
	})

	resolver := BrowserResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				ChromiumProfileRootDirCandidates: []string{filepath.Join(rootDir, "chromium")},
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.StoreType != "chromium-leveldb" {
		t.Fatalf("source.StoreType = %q, want chromium-leveldb", source.StoreType)
	}
	if source.WorkspaceID != "ws_123" {
		t.Fatalf("source.WorkspaceID = %q, want ws_123", source.WorkspaceID)
	}
}

func TestBrowserResolverDoesNotMergeUnmatchedWorkspacePayload(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "chromium", "Default")
	stateDir := filepath.Join(profileDir, "Local Storage", "leveldb")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(stateDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(stateDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	rootPayload := `{"token":"` + fakeJWT(map[string]any{
		"workspace":     "ws_good",
		"workspaceUser": "wu_456",
	}) + `"}`
	if err := db.Put([]byte("_https://app.pumble.com\x00\x01persist:pmbl-root"), append([]byte{1}, encodeUTF16LEBrowser(rootPayload)...), nil); err != nil {
		t.Fatalf("db.Put(root) error = %v", err)
	}
	if err := db.Put([]byte("_https://app.pumble.com\x00\x01wspace_ws_bad"), append([]byte{1}, encodeUTF16LEBrowser(`{"id":"ws_bad"}`)...), nil); err != nil {
		t.Fatalf("db.Put(workspace) error = %v", err)
	}
	_ = db.Close()
	cookieDB := filepath.Join(profileDir, "Cookies")
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{
		{name: "AuthToken", value: "cookie-token", host: "files.pumble.com"},
	})

	source, err := (BrowserResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{ChromiumCookieDBCandidates: []string{cookieDB}}, nil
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

func TestBrowserResolverSupportsTokenOnlyFirefoxSource(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "firefox.default")
	storageDir := filepath.Join(profileDir, "storage", "default", "https+++app.pumble.com", "ls")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(storageDir) error = %v", err)
	}
	stateDB := filepath.Join(storageDir, "data.sqlite")
	state, err := sql.Open("sqlite", stateDB)
	if err != nil {
		t.Fatalf("sql.Open(stateDB) error = %v", err)
	}
	if _, err := state.Exec("create table data (value blob)"); err != nil {
		t.Fatalf("create table data error = %v", err)
	}
	token := fakeJWT(map[string]any{"workspace": "ws_123", "workspaceUser": "wu_456"})
	payload := fixtureStatePayload(t, "browser_state.json", token)
	if _, err := state.Exec("insert into data (value) values (?)", snappy.Encode(nil, []byte(payload))); err != nil {
		t.Fatalf("insert state error = %v", err)
	}
	_ = state.Close()

	resolver := BrowserResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{FirefoxProfilesRootDirCandidates: []string{rootDir}}, nil
	}}
	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.AuthToken != token {
		t.Fatalf("source.AuthToken = %q, want token-only browser source", source.AuthToken)
	}
	if source.CookieHeader != "" {
		t.Fatalf("source.CookieHeader = %q, want empty cookie header", source.CookieHeader)
	}
}

func TestBrowserResolverMergesFirefoxWorkspacePayloadWhenPresent(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "firefox.default")
	storageDir := filepath.Join(profileDir, "storage", "default", "https+++app.pumble.com", "ls")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(storageDir) error = %v", err)
	}
	stateDB := filepath.Join(storageDir, "data.sqlite")
	state, err := sql.Open("sqlite", stateDB)
	if err != nil {
		t.Fatalf("sql.Open(stateDB) error = %v", err)
	}
	if _, err := state.Exec("create table data (key text, value blob)"); err != nil {
		t.Fatalf("create table data error = %v", err)
	}
	token := fakeJWT(map[string]any{"workspace": "ws_123"})
	if _, err := state.Exec("insert into data (key, value) values (?, ?)", "persist:pmbl-root", snappy.Encode(nil, []byte(`{"token":"`+token+`"}`))); err != nil {
		t.Fatalf("insert root state error = %v", err)
	}
	if _, err := state.Exec("insert into data (key, value) values (?, ?)", "wspace_ws_123", snappy.Encode(nil, []byte(`{"id":"ws_123","workspaceUserId":"wu_456"}`))); err != nil {
		t.Fatalf("insert workspace state error = %v", err)
	}
	_ = state.Close()

	resolver := BrowserResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{FirefoxProfilesRootDirCandidates: []string{rootDir}}, nil
	}}
	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.WorkspaceUserID != "wu_456" {
		t.Fatalf("source.WorkspaceUserID = %q, want wu_456", source.WorkspaceUserID)
	}
}

func TestBrowserResolverPrefersHostCookieAndSkipsExpiredRows(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "firefox.default")
	storageDir := filepath.Join(profileDir, "storage", "default", "https+++app.pumble.com", "ls")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(storageDir) error = %v", err)
	}

	stateDB := filepath.Join(storageDir, "data.sqlite")
	state, err := sql.Open("sqlite", stateDB)
	if err != nil {
		t.Fatalf("sql.Open(stateDB) error = %v", err)
	}
	if _, err := state.Exec("create table data (value blob)"); err != nil {
		t.Fatalf("create table data error = %v", err)
	}
	token := fakeJWT(map[string]any{"workspace": "ws_123", "workspaceUser": "wu_456"})
	payload := fixtureStatePayload(t, "browser_state.json", token)
	if _, err := state.Exec("insert into data (value) values (?)", snappy.Encode(nil, []byte(payload))); err != nil {
		t.Fatalf("insert state error = %v", err)
	}
	_ = state.Close()

	cookieDB := filepath.Join(profileDir, "cookies.sqlite")
	createFirefoxCookieDB(t, cookieDB, []cookieRow{
		{name: "AuthToken", value: "expired-token", host: "files.pumble.com", expiresUTC: time.Now().Add(-time.Hour).Unix()},
		{name: "AuthToken", value: "domain-token", host: ".files.pumble.com", expiresUTC: time.Now().Add(time.Hour).Unix()},
		{name: "AuthToken", value: "host-token", host: "files.pumble.com", expiresUTC: time.Now().Add(time.Hour).Unix()},
		{name: "Other", value: "other-token", host: "files.pumble.com", expiresUTC: time.Now().Add(time.Hour).Unix()},
	})

	resolver := BrowserResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				FirefoxProfilesRootDirCandidates: []string{rootDir},
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.CookieHeader != "AuthToken=host-token; Other=other-token; AuthToken=domain-token" {
		t.Fatalf("source.CookieHeader = %q, want host-preferred non-expired cookies with domain duplicate preserved", source.CookieHeader)
	}
}

func createFirefoxCookieDB(t *testing.T, path string, rows []cookieRow) {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open(%s) error = %v", path, err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.Exec("create table moz_cookies (name text, value text, host text, expiry integer)"); err != nil {
		t.Fatalf("create table moz_cookies error = %v", err)
	}
	if _, err := db.Exec("alter table moz_cookies add column path text"); err != nil {
		t.Fatalf("create table moz_cookies error = %v", err)
	}
	for _, row := range rows {
		if _, err := db.Exec(
			"insert into moz_cookies (name, value, host, expiry, path) values (?, ?, ?, ?, ?)",
			row.name,
			row.value,
			row.host,
			row.expiresUTC,
			row.path,
		); err != nil {
			t.Fatalf("insert Firefox cookie row error = %v", err)
		}
	}
}

func TestBrowserResolverTreatsChromiumWebKitExpiryAsExpired(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "chromium", "Default")
	stateDir := filepath.Join(profileDir, "Local Storage", "leveldb")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(stateDir) error = %v", err)
	}
	db, err := leveldb.OpenFile(stateDir, nil)
	if err != nil {
		t.Fatalf("leveldb.OpenFile() error = %v", err)
	}
	payload := `{"id":"ws_123","token":"` + fakeJWT(map[string]any{
		"workspace":     "ws_123",
		"workspaceUser": "wu_456",
	}) + `"}`
	value := append([]byte{1}, encodeUTF16LEBrowser(payload)...)
	if err := db.Put([]byte("_https://app.pumble.com\x00\x01persist:pmbl-root"), value, nil); err != nil {
		t.Fatalf("db.Put() error = %v", err)
	}
	_ = db.Close()

	cookieDB := filepath.Join(profileDir, "Cookies")
	webkitNow := func(delta time.Duration) int64 {
		return time.Now().Add(delta).UnixMicro() + 11_644_473_600_000_000
	}
	createCookieDB(t, cookieDB, "cookies", "host_key", []cookieRow{
		{name: "AuthToken", value: "expired-host", host: "files.pumble.com", expiresUTC: webkitNow(-time.Hour)},
		{name: "AuthToken", value: "domain-token", host: ".files.pumble.com", expiresUTC: webkitNow(time.Hour)},
	})

	resolver := BrowserResolver{
		PathProvider: func() (paths.LinuxSessionPaths, error) {
			return paths.LinuxSessionPaths{
				ChromiumCookieDBCandidates: []string{cookieDB},
			}, nil
		},
	}

	source, err := resolver.Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.CookieHeader != "AuthToken=domain-token" {
		t.Fatalf("source.CookieHeader = %q, want non-expired domain cookie after expired host cookie is filtered", source.CookieHeader)
	}
}

func TestCopyToTempCopiesRollbackJournalSidecar(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "cookies.sqlite")
	if err := os.WriteFile(dbPath, []byte("db"), 0o600); err != nil {
		t.Fatalf("WriteFile(db) error = %v", err)
	}
	if err := os.WriteFile(dbPath+"-journal", []byte("journal"), 0o600); err != nil {
		t.Fatalf("WriteFile(journal) error = %v", err)
	}

	copiedPath, cleanup, err := copyToTemp(dbPath)
	if err != nil {
		t.Fatalf("copyToTemp() error = %v", err)
	}
	defer cleanup()

	raw, err := os.ReadFile(copiedPath + "-journal")
	if err != nil {
		t.Fatalf("ReadFile(copied journal) error = %v", err)
	}
	if string(raw) != "journal" {
		t.Fatalf("copied journal = %q, want %q", string(raw), "journal")
	}
}

func TestBrowserResolverPreservesCookiePathPrecedence(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "firefox.default")
	storageDir := filepath.Join(profileDir, "storage", "default", "https+++app.pumble.com", "ls")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(storageDir) error = %v", err)
	}
	stateDB := filepath.Join(storageDir, "data.sqlite")
	state, err := sql.Open("sqlite", stateDB)
	if err != nil {
		t.Fatalf("sql.Open(stateDB) error = %v", err)
	}
	if _, err := state.Exec("create table data (value blob)"); err != nil {
		t.Fatalf("create table data error = %v", err)
	}
	token := fakeJWT(map[string]any{"workspace": "ws_123", "workspaceUser": "wu_456"})
	payload := fixtureStatePayload(t, "browser_state.json", token)
	if _, err := state.Exec("insert into data (value) values (?)", snappy.Encode(nil, []byte(payload))); err != nil {
		t.Fatalf("insert state error = %v", err)
	}
	_ = state.Close()

	cookieDB := filepath.Join(profileDir, "cookies.sqlite")
	createFirefoxCookieDB(t, cookieDB, []cookieRow{
		{name: "AuthToken", value: "root-token", host: "files.pumble.com", path: "/", expiresUTC: time.Now().Add(time.Hour).Unix()},
		{name: "AuthToken", value: "deep-token", host: "files.pumble.com", path: "/workspace/files", expiresUTC: time.Now().Add(time.Hour).Unix()},
	})

	source, err := (BrowserResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{FirefoxProfilesRootDirCandidates: []string{rootDir}}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.CookieHeader != "AuthToken=deep-token; AuthToken=root-token" {
		t.Fatalf("source.CookieHeader = %q, want path-preferred duplicate cookies", source.CookieHeader)
	}
	if got := source.CookieHeaderForURL("https://files.pumble.com/upload/files"); got != "AuthToken=root-token" {
		t.Fatalf("CookieHeaderForURL(upload) = %q, want root-path cookie only", got)
	}
	if got := source.CookieHeaderForURL("https://files.pumble.com/workspace/files/doc.pdf"); got != "AuthToken=deep-token; AuthToken=root-token" {
		t.Fatalf("CookieHeaderForURL(workspace file) = %q, want deep+root cookies", got)
	}
	if got := source.CookieHeaderForURL("https://files.pumble.com/outside/doc.pdf"); got != "AuthToken=root-token" {
		t.Fatalf("CookieHeaderForURL(outside path) = %q, want only root-path cookie", got)
	}
}

func TestSQLiteCookieHostsExcludesBareParentHostCandidates(t *testing.T) {
	t.Parallel()

	hosts := sqliteCookieHosts("files.pumble.com")
	for _, host := range hosts {
		if host == "pumble.com" {
			t.Fatalf("sqliteCookieHosts() = %#v, want no bare parent host candidate", hosts)
		}
	}
}

func TestLoadSQLiteCookiesRejectsEncryptedMatchingCookieRows(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "Cookies")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open(%s) error = %v", dbPath, err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.Exec("create table cookies (name text, value text, encrypted_value text, host_key text, path text, expires_utc integer)"); err != nil {
		t.Fatalf("create table cookies error = %v", err)
	}
	if _, err := db.Exec(
		"insert into cookies (name, value, encrypted_value, host_key, path, expires_utc) values (?, ?, ?, ?, ?, ?)",
		"AuthToken",
		"",
		"encrypted",
		"files.pumble.com",
		"/",
		0,
	); err != nil {
		t.Fatalf("insert encrypted row error = %v", err)
	}
	if _, err := db.Exec(
		"insert into cookies (name, value, encrypted_value, host_key, path, expires_utc) values (?, ?, ?, ?, ?, ?)",
		"AuthToken",
		"stale-parent",
		"",
		".pumble.com",
		"/",
		0,
	); err != nil {
		t.Fatalf("insert parent row error = %v", err)
	}

	_, _, err = loadSQLiteCookies(dbPath, "files.pumble.com", "cookies")
	if err == nil {
		t.Fatal("loadSQLiteCookies() error = nil, want encrypted-cookie rejection")
	}
	if !strings.Contains(err.Error(), "encrypted") {
		t.Fatalf("loadSQLiteCookies() error = %q, want encrypted-cookie message", err.Error())
	}
}

func TestLoadSQLiteCookiesIgnoresUnrelatedEncryptedCookieRows(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "Cookies")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open(%s) error = %v", dbPath, err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.Exec("create table cookies (name text, value text, encrypted_value text, host_key text, path text, expires_utc integer)"); err != nil {
		t.Fatalf("create table cookies error = %v", err)
	}
	if _, err := db.Exec(
		"insert into cookies (name, value, encrypted_value, host_key, path, expires_utc) values (?, ?, ?, ?, ?, ?)",
		"OtherCookie",
		"",
		"encrypted",
		"files.pumble.com",
		"/",
		0,
	); err != nil {
		t.Fatalf("insert encrypted row error = %v", err)
	}
	if _, err := db.Exec(
		"insert into cookies (name, value, encrypted_value, host_key, path, expires_utc) values (?, ?, ?, ?, ?, ?)",
		"AuthToken",
		"cookie-token",
		"",
		"files.pumble.com",
		"/",
		0,
	); err != nil {
		t.Fatalf("insert auth row error = %v", err)
	}

	cookies, header, err := loadSQLiteCookies(dbPath, "files.pumble.com", "cookies")
	if err != nil {
		t.Fatalf("loadSQLiteCookies() error = %v", err)
	}
	if header != "AuthToken=cookie-token" {
		t.Fatalf("header = %q, want %q", header, "AuthToken=cookie-token")
	}
	if len(cookies) != 1 || cookies[0].Name != "AuthToken" {
		t.Fatalf("cookies = %#v, want only AuthToken cookie preserved", cookies)
	}
}

func TestBrowserResolverPreservesDomainDistinctDuplicateCookies(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "firefox.default")
	storageDir := filepath.Join(profileDir, "storage", "default", "https+++app.pumble.com", "ls")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(storageDir) error = %v", err)
	}
	stateDB := filepath.Join(storageDir, "data.sqlite")
	state, err := sql.Open("sqlite", stateDB)
	if err != nil {
		t.Fatalf("sql.Open(stateDB) error = %v", err)
	}
	if _, err := state.Exec("create table data (value blob)"); err != nil {
		t.Fatalf("create table data error = %v", err)
	}
	token := fakeJWT(map[string]any{"workspace": "ws_123", "workspaceUser": "wu_456"})
	payload := fixtureStatePayload(t, "browser_state.json", token)
	if _, err := state.Exec("insert into data (value) values (?)", snappy.Encode(nil, []byte(payload))); err != nil {
		t.Fatalf("insert state error = %v", err)
	}
	_ = state.Close()

	cookieDB := filepath.Join(profileDir, "cookies.sqlite")
	createFirefoxCookieDB(t, cookieDB, []cookieRow{
		{name: "AuthToken", value: "host-token", host: "files.pumble.com", expiresUTC: time.Now().Add(time.Hour).Unix(), path: "/"},
		{name: "AuthToken", value: "domain-token", host: ".files.pumble.com", expiresUTC: time.Now().Add(time.Hour).Unix(), path: "/"},
	})

	source, err := (BrowserResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{FirefoxProfilesRootDirCandidates: []string{rootDir}}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if got := source.CookieHeaderForURL("https://files.pumble.com/upload/files"); got != "AuthToken=host-token; AuthToken=domain-token" {
		t.Fatalf("CookieHeaderForURL(upload) = %q, want host+domain duplicate cookies preserved", got)
	}
}

func TestBrowserResolverPrefersMoreSpecificParentDomainCookies(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "firefox.default")
	storageDir := filepath.Join(profileDir, "storage", "default", "https+++app.pumble.com", "ls")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(storageDir) error = %v", err)
	}
	stateDB := filepath.Join(storageDir, "data.sqlite")
	state, err := sql.Open("sqlite", stateDB)
	if err != nil {
		t.Fatalf("sql.Open(stateDB) error = %v", err)
	}
	if _, err := state.Exec("create table data (value blob)"); err != nil {
		t.Fatalf("create table data error = %v", err)
	}
	token := fakeJWT(map[string]any{"workspace": "ws_123", "workspaceUser": "wu_456"})
	payload := fixtureStatePayload(t, "browser_state.json", token)
	if _, err := state.Exec("insert into data (value) values (?)", snappy.Encode(nil, []byte(payload))); err != nil {
		t.Fatalf("insert state error = %v", err)
	}
	_ = state.Close()

	cookieDB := filepath.Join(profileDir, "cookies.sqlite")
	createFirefoxCookieDB(t, cookieDB, []cookieRow{
		{name: "AuthToken", value: "files-token", host: ".files.pumble.com", expiresUTC: time.Now().Add(time.Hour).Unix(), path: "/"},
		{name: "AuthToken", value: "parent-token", host: ".pumble.com", expiresUTC: time.Now().Add(time.Hour).Unix(), path: "/"},
	})

	source, err := (BrowserResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{FirefoxProfilesRootDirCandidates: []string{rootDir}}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if got := source.CookieHeaderForURL("https://files.pumble.com/upload/files"); got != "AuthToken=files-token; AuthToken=parent-token" {
		t.Fatalf("CookieHeaderForURL(upload) = %q, want specific parent-domain cookie before broader parent-domain cookie", got)
	}
}

func TestBrowserResolverIncludesBareParentHostCookiesForFilesSubdomain(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	profileDir := filepath.Join(rootDir, "firefox.default")
	storageDir := filepath.Join(profileDir, "storage", "default", "https+++app.pumble.com", "ls")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(storageDir) error = %v", err)
	}
	stateDB := filepath.Join(storageDir, "data.sqlite")
	state, err := sql.Open("sqlite", stateDB)
	if err != nil {
		t.Fatalf("sql.Open(stateDB) error = %v", err)
	}
	if _, err := state.Exec("create table data (value blob)"); err != nil {
		t.Fatalf("create table data error = %v", err)
	}
	token := fakeJWT(map[string]any{"workspace": "ws_123", "workspaceUser": "wu_456"})
	payload := fixtureStatePayload(t, "browser_state.json", token)
	if _, err := state.Exec("insert into data (value) values (?)", snappy.Encode(nil, []byte(payload))); err != nil {
		t.Fatalf("insert state error = %v", err)
	}
	_ = state.Close()

	cookieDB := filepath.Join(profileDir, "cookies.sqlite")
	createFirefoxCookieDB(t, cookieDB, []cookieRow{
		{name: "AuthToken", value: "bare-parent", host: "pumble.com", path: "/", expiresUTC: time.Now().Add(time.Hour).Unix()},
		{name: "AuthToken", value: "dotted-parent", host: ".pumble.com", path: "/", expiresUTC: time.Now().Add(time.Hour).Unix()},
	})

	source, err := (BrowserResolver{PathProvider: func() (paths.LinuxSessionPaths, error) {
		return paths.LinuxSessionPaths{FirefoxProfilesRootDirCandidates: []string{rootDir}}, nil
	}}).Resolve(context.Background())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if source.CookieHeader != "AuthToken=dotted-parent" {
		t.Fatalf("source.CookieHeader = %q, want only dotted parent-domain cookies to match files host", source.CookieHeader)
	}
}

func TestCookieHeaderForURLReturnsEmptyWhenStructuredCookiesDoNotMatchPath(t *testing.T) {
	t.Parallel()

	source := files.SessionSource{
		CookieHeader: "AuthToken=deep-token",
		Cookies: []files.SessionCookie{
			{Name: "AuthToken", Value: "deep-token", Domain: "files.pumble.com", Path: "/workspace/files"},
		},
	}

	if got := source.CookieHeaderForURL("https://files.pumble.com/upload/files"); got != "" {
		t.Fatalf("CookieHeaderForURL(upload) = %q, want empty when no structured cookie matches path", got)
	}
}

func TestCookieHeaderForURLIgnoresQueryAndFragmentForPathMatching(t *testing.T) {
	t.Parallel()

	source := files.SessionSource{
		Cookies: []files.SessionCookie{
			{Name: "AuthToken", Value: "exact-token", Domain: "files.pumble.com", Path: "/workspace/file.pdf"},
		},
	}
	if got := source.CookieHeaderForURL("https://files.pumble.com/workspace/file.pdf?sig=1#page=2"); got != "AuthToken=exact-token" {
		t.Fatalf("CookieHeaderForURL(query-bearing URL) = %q, want exact path cookie", got)
	}
}

func encodeUTF16LEBrowser(value string) []byte {
	encoded := make([]byte, 0, len(value)*2)
	for _, r := range value {
		encoded = append(encoded, byte(r), byte(r>>8))
	}
	return encoded
}
