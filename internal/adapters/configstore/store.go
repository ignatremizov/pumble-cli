package configstore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ignat/pumble-cli/internal/core/alias"
	"github.com/ignat/pumble-cli/internal/core/auth"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

const (
	profileFilename = "profile.json"
	aliasesFilename = "aliases.json"
)

var (
	currentUIDFunc  = os.Geteuid
	fileOwnerIDFunc = fileOwnerID
)

// Store persists CLI-owned configuration under one config directory.
type Store struct {
	dir string
	now func() time.Time
}

// NewStore returns a local config store rooted at dir.
func NewStore(dir string, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{dir: dir, now: now}
}

// Dir returns the store root directory.
func (store *Store) Dir() string {
	return store.dir
}

// ProfilePath returns the saved profile path.
func (store *Store) ProfilePath() string {
	return filepath.Join(store.dir, profileFilename)
}

// ProfileExists reports whether a saved profile path currently exists.
func (store *Store) ProfileExists() bool {
	_, err := os.Stat(store.ProfilePath())
	return err == nil
}

// AliasesPath returns the alias catalog path.
func (store *Store) AliasesPath() string {
	return filepath.Join(store.dir, aliasesFilename)
}

// SaveProfile writes the one saved profile with required permissions.
func (store *Store) SaveProfile(_ context.Context, profile auth.Profile) error {
	profile = profile.Normalize(store.now())
	if profile.SavedAPIKey == "" {
		return auth.ErrInvalidProfile("savedApiKey is required")
	}
	if err := profile.Validate(); err != nil {
		return err
	}
	if err := ensurePrivateDir(store.dir); err != nil {
		return err
	}
	if err := validateExistingWritablePrivateFile(store.ProfilePath(), "saved profile", 0o600); err != nil {
		return err
	}
	if _, err := os.Stat(store.ProfilePath()); err == nil {
		var existing auth.Profile
		if err := readJSONFile(store.ProfilePath(), &existing); err == nil && !existing.CreatedAt.IsZero() {
			profile.CreatedAt = existing.CreatedAt.UTC()
		}
	} else if !os.IsNotExist(err) {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect saved profile path", err)
	}
	return writeJSONFile(store.ProfilePath(), profile, 0o600)
}

// LoadProfile reads the saved profile after validating directory and file permissions.
func (store *Store) LoadProfile(_ context.Context) (*auth.Profile, error) {
	if err := store.ValidateSavedCredentialPermissions(); err != nil {
		return nil, err
	}
	var profile auth.Profile
	if err := readJSONFile(store.ProfilePath(), &profile); err != nil {
		return nil, err
	}
	if err := profile.Validate(); err != nil {
		return nil, err
	}
	return &profile, nil
}

// SaveAliases writes the alias catalog with the same local-only permissions.
func (store *Store) SaveAliases(_ context.Context, catalog alias.Catalog) error {
	if err := ensurePrivateDir(store.dir); err != nil {
		return err
	}
	if err := validateExistingWritablePrivateFile(store.AliasesPath(), "alias catalog", 0o600); err != nil {
		return err
	}
	preparedCatalog, err := prepareAliasCatalog(catalog, store.now())
	if err != nil {
		return err
	}
	return writeJSONFile(store.AliasesPath(), preparedCatalog, 0o600)
}

// LoadAliases reads the alias catalog if present.
func (store *Store) LoadAliases(_ context.Context) (*alias.Catalog, error) {
	if err := validatePrivateDir(store.dir); err != nil {
		if isMissingPathError(err) {
			return &alias.Catalog{}, nil
		}
		return nil, err
	}
	if err := validateOptionalPrivateFile(store.AliasesPath(), "alias catalog"); err != nil {
		if isMissingPathError(err) {
			return &alias.Catalog{}, nil
		}
		return nil, err
	}
	var catalog alias.Catalog
	if err := readJSONFile(store.AliasesPath(), &catalog); err != nil {
		if isMissingPathError(err) {
			return &alias.Catalog{}, nil
		}
		return nil, err
	}
	preparedCatalog, err := prepareAliasCatalog(catalog, store.now())
	if err != nil {
		return nil, err
	}
	return preparedCatalog, nil
}

// ValidateSavedCredentialPermissions enforces local-only access rules for the saved profile.
func (store *Store) ValidateSavedCredentialPermissions() error {
	if err := validatePrivateDir(store.dir); err != nil {
		return err
	}
	return validatePrivateFile(store.ProfilePath())
}

// ValidateDirPermissions enforces local-only access rules for the config directory itself.
func (store *Store) ValidateDirPermissions() error {
	return validatePrivateDir(store.dir)
}

func ensurePrivateDir(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to normalize config directory", err)
	}
	_, statErr := os.Lstat(absPath)
	existed := statErr == nil
	if statErr != nil && !os.IsNotExist(statErr) {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to inspect config directory", statErr)
	}
	if err := secureEnsureDirTree(absPath, 0o700); err != nil {
		return err
	}
	if err := rejectSymlink(absPath, "config directory"); err != nil {
		return err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config directory is missing after creation", err)
	}
	if err := validateLocalOwnership(absPath, info); err != nil {
		return err
	}
	if !existed || info.Mode().Perm() != 0o700 {
		if err := os.Chmod(absPath, 0o700); err != nil {
			return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to set config directory permissions", err)
		}
	}
	return nil
}

func secureEnsureDirTree(path string, mode os.FileMode) error {
	path = filepath.Clean(path)
	volume := filepath.VolumeName(path)
	remainder := strings.TrimPrefix(path, volume)
	current := volume
	if strings.HasPrefix(remainder, string(os.PathSeparator)) {
		current += string(os.PathSeparator)
		remainder = strings.TrimPrefix(remainder, string(os.PathSeparator))
	}
	if current == "" {
		current = "."
	}
	for _, part := range strings.Split(remainder, string(os.PathSeparator)) {
		if strings.TrimSpace(part) == "" || part == "." {
			continue
		}
		next := filepath.Join(current, part)
		info, err := os.Lstat(next)
		switch {
		case err == nil:
			if info.Mode()&os.ModeSymlink != 0 {
				return coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config directory must not use symlinked paths")
			}
			if !info.IsDir() {
				return coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config path is not a directory")
			}
		case os.IsNotExist(err):
			if err := os.Mkdir(next, mode); err != nil && !os.IsExist(err) {
				return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to create config directory", err)
			}
		default:
			return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to inspect config directory", err)
		}
		if err := rejectSymlink(next, "config directory"); err != nil {
			return err
		}
		current = next
	}
	return nil
}

func validatePrivateDir(path string) error {
	if err := rejectSymlink(path, "config directory"); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config directory is missing", err)
	}
	if !info.IsDir() {
		return coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config path is not a directory")
	}
	if info.Mode().Perm() != 0o700 {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config directory must use 0700 permissions"),
			map[string]any{"path": path, "mode": fmt.Sprintf("%#o", info.Mode().Perm())},
		)
	}
	if err := validateLocalOwnership(path, info); err != nil {
		return err
	}
	return nil
}

func validatePrivateFile(path string) error {
	if err := rejectSymlink(path, "saved profile"); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "saved profile is missing", err)
	}
	if info.Mode().Perm() != 0o600 {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "saved profile must use 0600 permissions"),
			map[string]any{"path": path, "mode": fmt.Sprintf("%#o", info.Mode().Perm())},
		)
	}
	if !info.Mode().IsRegular() {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "saved profile must be a regular file"),
			map[string]any{"path": path, "mode": info.Mode().String()},
		)
	}
	if err := validateLocalOwnership(path, info); err != nil {
		return err
	}
	return nil
}

func validateLocalOwnership(path string, info os.FileInfo) error {
	ownerID, err := fileOwnerIDFunc(info)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect config ownership", err)
	}
	currentUID := currentUIDFunc()
	if ownerID != currentUID {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config storage must be owned by the local user"),
			map[string]any{"path": path, "ownerUid": ownerID, "currentUid": currentUID},
		)
	}
	return nil
}

func fileOwnerID(info os.FileInfo) (int, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat == nil {
		return 0, fmt.Errorf("missing stat owner metadata")
	}
	return int(stat.Uid), nil
}

func writeJSONFile(path string, value any, mode os.FileMode) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "failed to serialize config data", err)
	}
	return writeJSONFileAtomically(path, append(data, '\n'), mode)
}

func readJSONFile(path string, target any) error {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to read config file", err)
	}
	defer func() {
		_ = file.Close()
	}()
	info, err := file.Stat()
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect config file", err)
	}
	if !info.Mode().IsRegular() {
		return coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "config file must be a regular file")
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to read config file", err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "failed to parse config file", err)
	}
	return nil
}

func isMissingPathError(err error) bool {
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		return false
	}
	return appErr.Cause != nil && os.IsNotExist(appErr.Cause)
}

func validateExistingWritablePrivateFile(path, label string, requiredMode os.FileMode) error {
	if err := rejectSymlink(path, label); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, fmt.Sprintf("failed to inspect existing %s", label), err)
	}
	if info.Mode().Perm() != requiredMode {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, fmt.Sprintf("%s must use %#o permissions before rewrite", label, requiredMode)),
			map[string]any{"path": path, "mode": fmt.Sprintf("%#o", info.Mode().Perm())},
		)
	}
	if !info.Mode().IsRegular() {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, fmt.Sprintf("%s must be a regular file before rewrite", label)),
			map[string]any{"path": path, "mode": info.Mode().String()},
		)
	}
	return validateLocalOwnership(path, info)
}

func validateOptionalPrivateFile(path, label string) error {
	if err := rejectSymlink(path, label); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, fmt.Sprintf("%s is missing", label), err)
	}
	if info.Mode().Perm() != 0o600 {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, fmt.Sprintf("%s must use 0600 permissions", label)),
			map[string]any{"path": path, "mode": fmt.Sprintf("%#o", info.Mode().Perm())},
		)
	}
	if !info.Mode().IsRegular() {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, fmt.Sprintf("%s must be a regular file", label)),
			map[string]any{"path": path, "mode": info.Mode().String()},
		)
	}
	if err := validateLocalOwnership(path, info); err != nil {
		return err
	}
	return nil
}

func rejectSymlink(path, label string) error {
	for _, candidatePath := range symlinkCheckCandidates(path) {
		info, err := os.Lstat(candidatePath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, fmt.Sprintf("failed to inspect %s", label), err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, fmt.Sprintf("%s must not use symlinked paths", label)),
				map[string]any{"path": candidatePath, "requestedPath": path},
			)
		}
	}
	return nil
}

func symlinkCheckCandidates(path string) []string {
	cleaned := filepath.Clean(path)
	parts := []string{cleaned}
	current := cleaned

	for {
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		parts = append(parts, parent)
		current = parent
	}

	return parts
}

func prepareAliasCatalog(catalog alias.Catalog, now time.Time) (*alias.Catalog, error) {
	if !now.IsZero() {
		for index := range catalog.Entries {
			if catalog.Entries[index].CreatedAt.IsZero() {
				catalog.Entries[index].CreatedAt = now
			}
			if catalog.Entries[index].UpdatedAt.IsZero() {
				catalog.Entries[index].UpdatedAt = now
			}
		}
	}
	service := alias.Service{}
	preparedEntries, err := service.Prepare(catalog.Entries)
	if err != nil {
		return nil, err
	}
	return &alias.Catalog{Entries: preparedEntries}, nil
}

func writeJSONFileAtomically(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tempPath := filepath.Join(dir, "."+filepath.Base(path)+".tmp-"+strconv.FormatInt(time.Now().UnixNano(), 10))

	file, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, mode)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to create config file", err)
	}

	success := false
	defer func() {
		_ = file.Close()
		if !success {
			_ = os.Remove(tempPath)
		}
	}()

	if _, err := file.Write(data); err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to write config file", err)
	}
	if err := file.Sync(); err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to sync config file", err)
	}
	if err := file.Close(); err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to finalize config file", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to install config file", err)
	}
	dirHandle, err := os.Open(dir)
	if err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to open config directory for sync", err)
	}
	if err := dirHandle.Sync(); err != nil {
		_ = dirHandle.Close()
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to sync config directory", err)
	}
	if err := dirHandle.Close(); err != nil {
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "failed to close config directory", err)
	}
	success = true
	return nil
}
