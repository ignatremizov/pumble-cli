package sessionstore

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/golang/snappy"
	"github.com/syndtr/goleveldb/leveldb"
	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite" // Register the pure-Go SQLite driver for copied browser/session databases.

	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/platform/paths"
)

type pathProvider func() (paths.LinuxSessionPaths, error)

func defaultPathProvider() (paths.LinuxSessionPaths, error) {
	return paths.DefaultLinuxSessionPaths()
}

// BrowserResolver resolves browser-backed local session data, preferring Firefox and then Chromium-family profiles.
type BrowserResolver struct {
	PathProvider pathProvider
}

// Resolve resolves one browser-backed source.
func (resolver BrowserResolver) Resolve(ctx context.Context) (files.SessionSource, error) {
	sources, err := resolver.ResolveAll(ctx)
	if err != nil {
		return files.SessionSource{}, err
	}
	return pickBestBrowserSource(sources)
}

// ResolveAll resolves every browser-backed session source that exposes any usable local auth material.
func (resolver BrowserResolver) ResolveAll(context.Context) ([]files.SessionSource, error) {
	pathProvider := resolver.PathProvider
	if pathProvider == nil {
		pathProvider = defaultPathProvider
	}
	sessionPaths, err := pathProvider()
	if err != nil {
		return nil, err
	}

	profiles := firefoxProfiles(sessionPaths.FirefoxProfilesRootDirCandidates)
	sources := make([]files.SessionSource, 0, len(profiles)+len(sessionPaths.ChromiumCookieDBCandidates))
	var failures []string
	for _, profile := range profiles {
		source, err := resolveFirefoxProfile(profile)
		if err == nil {
			sources = append(sources, source)
			continue
		}
		failures = append(failures, fmt.Sprintf("%s: %v", profile, err))
	}
	for _, cookieDB := range chromiumCookieDBCandidates(sessionPaths) {
		source, err := resolveChromiumProfile(cookieDB)
		if err == nil {
			sources = append(sources, source)
			continue
		}
		failures = append(failures, fmt.Sprintf("%s: %v", cookieDB, err))
	}
	if len(sources) > 0 {
		return sources, nil
	}
	if len(failures) == 0 {
		failures = append(failures, "no Firefox or Chromium browser profiles with session data found")
	}
	return nil, errors.New(strings.Join(failures, "; "))
}

func chromiumCookieDBCandidates(sessionPaths paths.LinuxSessionPaths) []string {
	candidates := append([]string(nil), sessionPaths.ChromiumCookieDBCandidates...)
	for _, rootDir := range sessionPaths.ChromiumProfileRootDirCandidates {
		rootDir = strings.TrimSpace(rootDir)
		if rootDir == "" {
			continue
		}
		entries, err := os.ReadDir(rootDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := strings.TrimSpace(entry.Name())
			if name != "Default" && !strings.HasPrefix(name, "Profile ") {
				continue
			}
			candidates = append(candidates, filepath.Join(rootDir, name, "Cookies"))
			candidates = append(candidates, filepath.Join(rootDir, name, "Network", "Cookies"))
		}
	}
	seen := make(map[string]struct{}, len(candidates))
	unique := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		unique = append(unique, candidate)
	}
	return unique
}

func pickBestBrowserSource(sources []files.SessionSource) (files.SessionSource, error) {
	if len(sources) == 0 {
		return files.SessionSource{}, errors.New("no Firefox or Chromium browser profiles with session data found")
	}
	bestIndex := 0
	bestScore := browserSourceScore(sources[0])
	for index := 1; index < len(sources); index++ {
		score := browserSourceScore(sources[index])
		if score > bestScore {
			bestIndex = index
			bestScore = score
		}
	}
	return sources[bestIndex], nil
}

func browserSourceScore(source files.SessionSource) int {
	score := 0
	if strings.TrimSpace(source.AuthToken) != "" {
		score += 4
	}
	if strings.TrimSpace(source.WorkspaceID) != "" && strings.TrimSpace(source.WorkspaceUserID) != "" {
		score += 2
	}
	if strings.TrimSpace(source.CookieHeader) != "" {
		score += 3
	}
	return score
}

func resolveChromiumProfile(cookieDB string) (files.SessionSource, error) {
	cookieDB = strings.TrimSpace(cookieDB)
	if cookieDB == "" {
		return files.SessionSource{}, errors.New("chromium cookie database path is empty")
	}
	profileDir := chromiumProfileDir(cookieDB)
	stateDir := filepath.Join(profileDir, "Local Storage", "leveldb")
	state, stateErr := loadChromiumState(stateDir)
	cookies, cookieHeader, cookieErr := loadSQLiteCookies(cookieDB, "files.pumble.com", "cookies")

	authToken := strings.TrimSpace(mapString(state, "token"))
	claims := parseJWTClaims(authToken)
	return finalizeSessionSource(files.SessionSource{
		Kind:            "browser",
		StoreType:       "chromium-leveldb",
		AuthToken:       authToken,
		CookieHeader:    strings.TrimSpace(cookieHeader),
		Cookies:         cookies,
		WorkspaceID:     firstNonEmpty(mapString(claims, "workspace"), mapString(state, "id")),
		WorkspaceUserID: firstNonEmpty(mapString(claims, "workspaceUser"), mapString(state, "workspaceUserId")),
	}, "chromium browser profile did not contain auth token or cookies", stateErr, cookieErr)
}

func chromiumProfileDir(cookieDB string) string {
	profileDir := filepath.Dir(strings.TrimSpace(cookieDB))
	if strings.EqualFold(filepath.Base(profileDir), "Network") {
		return filepath.Dir(profileDir)
	}
	return profileDir
}

func loadChromiumState(leveldbDir string) (map[string]any, error) {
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

	rootPayloads := make([]map[string]any, 0, 2)
	workspacePayloads := make([]map[string]any, 0, 4)
	for iter.Next() {
		key := string(iter.Key())
		if !strings.HasPrefix(key, "_https://app.pumble.com") {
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
		default:
			rootPayloads = append(rootPayloads, payload)
		}
	}
	if err := iter.Error(); err != nil {
		return nil, err
	}
	merged := selectSessionPayload(rootPayloads, workspacePayloads)
	if len(merged) == 0 {
		return nil, errors.New("no Chromium local-storage session state found")
	}
	return merged, nil
}

func copyToTemp(path string) (string, func(), error) {
	if err := rejectSymlinkedAncestors(path); err != nil {
		return "", nil, err
	}
	baseName := filepath.Base(path)
	tmpDir, err := os.MkdirTemp("", "pumble-cli-sqlite-*")
	if err != nil {
		return "", nil, err
	}
	copyOne := func(sourcePath, destPath string) error {
		info, err := os.Lstat(sourcePath)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return errors.New("browser session database must be a regular file")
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
			return errors.New("browser session database must be a regular file")
		}
		source := os.NewFile(uintptr(fd), sourcePath)
		defer func() { _ = source.Close() }()

		dest, err := os.Create(destPath)
		if err != nil {
			return err
		}
		if _, err := io.Copy(dest, source); err != nil {
			_ = dest.Close()
			return err
		}
		return dest.Close()
	}
	tmpPath := filepath.Join(tmpDir, baseName)
	if err := copyOne(path, tmpPath); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", nil, err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		sidecar := path + suffix
		if _, err := os.Lstat(sidecar); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			_ = os.RemoveAll(tmpDir)
			return "", nil, err
		}
		if err := copyOne(sidecar, tmpPath+suffix); err != nil {
			_ = os.RemoveAll(tmpDir)
			return "", nil, err
		}
	}
	return tmpPath, func() { _ = os.RemoveAll(tmpDir) }, nil
}

func loadSQLiteCookies(dbPath, host string, table string) ([]files.SessionCookie, string, error) {
	tmpDB, cleanup, err := copyToTemp(dbPath)
	if err != nil {
		return nil, "", err
	}
	defer cleanup()

	db, err := sql.Open("sqlite", tmpDB)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = db.Close() }()

	expiryColumn := "expires_utc"
	expiryExpr := "0"
	hasExpiryColumn, err := sqliteTableHasColumn(db, table, "expires_utc")
	if err != nil {
		return nil, "", err
	}
	if table == "moz_cookies" {
		expiryColumn = "expiry"
		hasExpiryColumn, err = sqliteTableHasColumn(db, table, "expiry")
		if err != nil {
			return nil, "", err
		}
	}
	if hasExpiryColumn {
		expiryExpr = expiryColumn
	}
	valueExpr := "value, ''"
	hasEncryptedValueColumn, err := sqliteTableHasColumn(db, table, "encrypted_value")
	if err != nil {
		return nil, "", err
	}
	if hasEncryptedValueColumn {
		valueExpr = "value, encrypted_value"
	}
	pathExpr := "''"
	hasPathColumn, err := sqliteTableHasColumn(db, table, "path")
	if err != nil {
		return nil, "", err
	}
	if hasPathColumn {
		pathExpr = "path"
	}
	hostColumn := "host_key"
	if table == "moz_cookies" {
		hostColumn = "host"
	}
	hostCandidates := sqliteCookieHosts(host)
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(hostCandidates)), ",")
	args := make([]any, 0, len(hostCandidates)+1)
	for _, candidate := range hostCandidates {
		args = append(args, candidate)
	}
	args = append(args, host)
	query := fmt.Sprintf(
		`select name, %s, %s, %s, %s from %s where %s in (`+placeholders+`) order by case when %s = ? then 0 else 1 end asc, length(%s) desc, length(%s) desc, %s desc, name asc`,
		valueExpr,
		hostColumn,
		expiryExpr,
		pathExpr,
		table,
		hostColumn,
		hostColumn,
		hostColumn,
		pathExpr,
		pathExpr,
	)
	if table == "moz_cookies" {
		query = fmt.Sprintf(
			`select name, value, '', %s, %s, %s from %s where %s in (`+placeholders+`) order by case when %s = ? then 0 else 1 end asc, length(%s) desc, length(%s) desc, %s desc, name asc`,
			hostColumn,
			expiryExpr,
			pathExpr,
			table,
			hostColumn,
			hostColumn,
			hostColumn,
			pathExpr,
			pathExpr,
		)
	}
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()

	pairs := make([]string, 0)
	cookies := make([]files.SessionCookie, 0)
	seenNames := make(map[string]struct{})
	encryptedNames := make([]string, 0)
	for rows.Next() {
		var name, value, encryptedValue, hostKey, path string
		var expiresUTC sql.NullInt64
		if err := rows.Scan(&name, &value, &encryptedValue, &hostKey, &expiresUTC, &path); err != nil {
			return nil, "", err
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if expiresUTC.Valid && cookieExpired(expiresUTC.Int64) {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" && strings.TrimSpace(encryptedValue) != "" {
			if isSessionAuthCookieName(name) {
				encryptedNames = append(encryptedNames, name)
			}
			continue
		}
		if value == "" {
			continue
		}
		dedupeKey := strings.Join([]string{name, strings.TrimSpace(hostKey), strings.TrimSpace(path)}, "\x00")
		if _, ok := seenNames[dedupeKey]; ok {
			continue
		}
		seenNames[dedupeKey] = struct{}{}
		cookies = append(cookies, files.SessionCookie{
			Name:   name,
			Value:  value,
			Domain: strings.TrimSpace(hostKey),
			Path:   strings.TrimSpace(path),
		})
		pairs = append(pairs, name+"="+value)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(encryptedNames) > 0 {
		return nil, "", fmt.Errorf("matching browser cookies are encrypted and unsupported: %s", strings.Join(encryptedNames, ", "))
	}
	if len(pairs) == 0 {
		return nil, "", errors.New("no matching cookies found")
	}
	return cookies, strings.Join(pairs, "; "), nil
}

func isSessionAuthCookieName(name string) bool {
	name = strings.TrimSpace(name)
	return name == "AuthToken" || strings.HasPrefix(name, "AuthToken-")
}

func rejectSymlinkedAncestors(path string) error {
	for current := filepath.Clean(filepath.Dir(path)); ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("session store path must not use symlinked parent directories")
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
	}
}

func sqliteCookieHosts(host string) []string {
	trimmed := strings.ToLower(strings.TrimSpace(host))
	if trimmed == "" {
		return nil
	}
	seen := make(map[string]struct{})
	result := make([]string, 0, 6)
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	add(trimmed)
	add("." + trimmed)
	parts := strings.Split(trimmed, ".")
	for index := 1; index < len(parts)-1; index++ {
		parent := strings.Join(parts[index:], ".")
		add("." + parent)
	}
	return result
}

func sqliteTableHasColumn(db *sql.DB, table string, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf(`select name from pragma_table_info(%q)`, table))
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false, err
		}
		if strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(column)) {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return false, nil
}

func cookieExpired(rawExpiry int64) bool {
	if rawExpiry <= 0 {
		return false
	}
	now := time.Now()
	switch {
	case rawExpiry > 11_644_473_600_000_000:
		return rawExpiry-11_644_473_600_000_000 <= now.UnixMicro()
	case rawExpiry > 1_000_000_000_000:
		return rawExpiry <= now.UnixMicro()
	case rawExpiry > 10_000_000_000:
		return rawExpiry <= now.UnixMilli()
	default:
		return rawExpiry <= now.Unix()
	}
}

func parseJWTClaims(token string) map[string]any {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil
	}
	payload := parts[1]
	if remainder := len(payload) % 4; remainder != 0 {
		payload += strings.Repeat("=", 4-remainder)
	}
	raw, err := base64.URLEncoding.DecodeString(payload)
	if err != nil {
		return nil
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil
	}
	return claims
}

func firefoxProfiles(rootCandidates []string) []string {
	profiles := make([]string, 0)
	for _, root := range rootCandidates {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			profiles = append(profiles, filepath.Join(root, entry.Name()))
		}
	}
	sort.Strings(profiles)
	return profiles
}

func decodeSnappyJSON(raw []byte) (map[string]any, error) {
	decoded, err := snappy.Decode(nil, raw)
	if err != nil {
		return nil, err
	}
	var payload map[string]any
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return nil, err
	}
	return payload, nil
}
