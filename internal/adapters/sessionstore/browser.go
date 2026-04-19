package sessionstore

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/golang/snappy"
	"github.com/syndtr/goleveldb/leveldb"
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
	for _, cookieDB := range sessionPaths.ChromiumCookieDBCandidates {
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
	stateDir := filepath.Join(filepath.Dir(cookieDB), "Local Storage", "leveldb")
	state, stateErr := loadChromiumState(stateDir)
	cookieHeader, cookieErr := loadSQLiteCookieHeader(cookieDB, "files.pumble.com", "cookies")

	authToken := strings.TrimSpace(mapString(state, "token"))
	claims := parseJWTClaims(authToken)
	return finalizeSessionSource(files.SessionSource{
		Kind:            "browser",
		StoreType:       "chromium-leveldb",
		AuthToken:       authToken,
		CookieHeader:    strings.TrimSpace(cookieHeader),
		WorkspaceID:     firstNonEmpty(mapString(state, "id"), mapString(claims, "workspace")),
		WorkspaceUserID: strings.TrimSpace(mapString(claims, "workspaceUser")),
	}, "chromium browser profile did not contain auth token or cookies", stateErr, cookieErr)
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
	source, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = source.Close() }()

	tmpFile, err := os.CreateTemp("", "pumble-cli-*")
	if err != nil {
		return "", nil, err
	}
	if _, err := io.Copy(tmpFile, source); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpFile.Name())
		return "", nil, err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpFile.Name())
		return "", nil, err
	}
	cleanup := func() {
		_ = os.Remove(tmpFile.Name())
	}
	return tmpFile.Name(), cleanup, nil
}

func loadSQLiteCookieHeader(dbPath, host string, table string) (string, error) {
	tmpDB, cleanup, err := copyToTemp(dbPath)
	if err != nil {
		return "", err
	}
	defer cleanup()

	db, err := sql.Open("sqlite", tmpDB)
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()

	expiryExpr := "0"
	hasExpiryColumn, err := sqliteTableHasColumn(db, table, "expires_utc")
	if err != nil {
		return "", err
	}
	if hasExpiryColumn {
		expiryExpr = "expires_utc"
	}
	query := fmt.Sprintf(
		`select name, value, host_key, %s from %s where host_key = ? or host_key = ? order by case when host_key = ? then 0 else 1 end asc, length(host_key) asc, name asc`,
		expiryExpr,
		table,
	)
	if table == "moz_cookies" {
		query = fmt.Sprintf(`select name, value, host, %s from moz_cookies where host = ? or host = ? order by case when host = ? then 0 else 1 end asc, length(host) asc, name asc`, expiryExpr)
	}
	rows, err := db.Query(query, host, "."+host, host)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()

	pairs := make([]string, 0)
	seenNames := make(map[string]struct{})
	for rows.Next() {
		var name, value, hostKey string
		var expiresUTC sql.NullInt64
		if err := rows.Scan(&name, &value, &hostKey, &expiresUTC); err != nil {
			return "", err
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		if expiresUTC.Valid && cookieExpired(expiresUTC.Int64) {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := seenNames[name]; ok {
			continue
		}
		seenNames[name] = struct{}{}
		pairs = append(pairs, name+"="+value)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(pairs) == 0 {
		return "", errors.New("no matching cookies found")
	}
	return strings.Join(pairs, "; "), nil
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
