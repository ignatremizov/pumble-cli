package configstore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/core/alias"
	"github.com/ignat/pumble-cli/internal/core/auth"
)

func TestValidateSavedCredentialPermissionsRejectsForeignOwnership(t *testing.T) {
	base := t.TempDir()
	store := NewStore(filepath.Join(base, "pumble-cli"), time.Now)
	if err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	originalCurrentUIDFunc := currentUIDFunc
	originalFileOwnerIDFunc := fileOwnerIDFunc
	t.Cleanup(func() {
		currentUIDFunc = originalCurrentUIDFunc
		fileOwnerIDFunc = originalFileOwnerIDFunc
	})

	currentUIDFunc = func() int { return 1000 }
	fileOwnerIDFunc = func(_ os.FileInfo) (int, error) { return 2000, nil }

	err := store.ValidateSavedCredentialPermissions()
	if err == nil {
		t.Fatal("ValidateSavedCredentialPermissions() error = nil, want ownership error")
	}
	if !strings.Contains(err.Error(), "owned by the local user") {
		t.Fatalf("ValidateSavedCredentialPermissions() error = %q, want ownership message", err.Error())
	}
}

func TestValidateSavedCredentialPermissionsAcceptsCurrentOwnership(t *testing.T) {
	base := t.TempDir()
	store := NewStore(filepath.Join(base, "pumble-cli"), time.Now)
	if err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"}); err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}

	if err := store.ValidateSavedCredentialPermissions(); err != nil {
		t.Fatalf("ValidateSavedCredentialPermissions() error = %v", err)
	}
}

func TestLoadAliasesMissingFileReturnsEmptyCatalog(t *testing.T) {
	base := t.TempDir()
	storeDir := filepath.Join(base, "pumble-cli")
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.Chmod(storeDir, 0o700); err != nil {
		t.Fatalf("Chmod() error = %v", err)
	}

	store := NewStore(storeDir, time.Now)
	catalog, err := store.LoadAliases(context.Background())
	if err != nil {
		t.Fatalf("LoadAliases() error = %v", err)
	}
	if catalog == nil {
		t.Fatal("LoadAliases() catalog = nil, want empty catalog")
	}
	if len(catalog.Entries) != 0 {
		t.Fatalf("LoadAliases() entries = %d, want 0", len(catalog.Entries))
	}
}

func TestLoadAliasesMissingStoreDirReturnsEmptyCatalog(t *testing.T) {
	base := t.TempDir()
	store := NewStore(filepath.Join(base, "pumble-cli"), time.Now)

	catalog, err := store.LoadAliases(context.Background())
	if err != nil {
		t.Fatalf("LoadAliases() error = %v", err)
	}
	if catalog == nil {
		t.Fatal("LoadAliases() catalog = nil, want empty catalog")
	}
	if len(catalog.Entries) != 0 {
		t.Fatalf("LoadAliases() entries = %d, want 0", len(catalog.Entries))
	}
}

func TestSaveProfileRejectsForeignOwnedExistingFile(t *testing.T) {
	base := t.TempDir()
	store := NewStore(filepath.Join(base, "pumble-cli"), time.Now)
	if err := os.MkdirAll(store.Dir(), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(store.ProfilePath(), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	originalCurrentUIDFunc := currentUIDFunc
	originalFileOwnerIDFunc := fileOwnerIDFunc
	t.Cleanup(func() {
		currentUIDFunc = originalCurrentUIDFunc
		fileOwnerIDFunc = originalFileOwnerIDFunc
	})

	currentUIDFunc = func() int { return 1000 }
	fileOwnerIDFunc = func(info os.FileInfo) (int, error) {
		if info.Name() == "profile.json" {
			return 2000, nil
		}
		return 1000, nil
	}

	err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"})
	if err == nil {
		t.Fatal("SaveProfile() error = nil, want ownership error")
	}
	if !strings.Contains(err.Error(), "owned by the local user") {
		t.Fatalf("SaveProfile() error = %q, want ownership message", err.Error())
	}
}

func TestSaveProfileRejectsExistingRelaxedModeFile(t *testing.T) {
	base := t.TempDir()
	store := NewStore(filepath.Join(base, "pumble-cli"), time.Now)
	if err := os.MkdirAll(store.Dir(), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(store.ProfilePath(), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"})
	if err == nil {
		t.Fatal("SaveProfile() error = nil, want relaxed-mode rejection")
	}
	if !strings.Contains(err.Error(), "0600") {
		t.Fatalf("SaveProfile() error = %q, want 0600 message", err.Error())
	}
}

func TestLoadAliasesRejectsRelaxedPermissions(t *testing.T) {
	base := t.TempDir()
	store := NewStore(filepath.Join(base, "pumble-cli"), time.Now)
	if err := os.MkdirAll(store.Dir(), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(store.AliasesPath(), []byte(`{"entries":[]}`), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err := store.LoadAliases(context.Background())
	if err == nil {
		t.Fatal("LoadAliases() error = nil, want permission error")
	}
	if !strings.Contains(err.Error(), "0600") {
		t.Fatalf("LoadAliases() error = %q, want 0600 message", err.Error())
	}
}

func TestLoadAliasesRejectsForeignOwnedFile(t *testing.T) {
	base := t.TempDir()
	store := NewStore(filepath.Join(base, "pumble-cli"), time.Now)
	if err := os.MkdirAll(store.Dir(), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(store.AliasesPath(), []byte(`{"entries":[]}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	originalCurrentUIDFunc := currentUIDFunc
	originalFileOwnerIDFunc := fileOwnerIDFunc
	t.Cleanup(func() {
		currentUIDFunc = originalCurrentUIDFunc
		fileOwnerIDFunc = originalFileOwnerIDFunc
	})

	currentUIDFunc = func() int { return 1000 }
	fileOwnerIDFunc = func(info os.FileInfo) (int, error) {
		if info.Name() == "aliases.json" {
			return 2000, nil
		}
		return 1000, nil
	}

	_, err := store.LoadAliases(context.Background())
	if err == nil {
		t.Fatal("LoadAliases() error = nil, want ownership error")
	}
	if !strings.Contains(err.Error(), "owned by the local user") {
		t.Fatalf("LoadAliases() error = %q, want ownership message", err.Error())
	}
}

func TestValidateSavedCredentialPermissionsRejectsSymlinkedProfile(t *testing.T) {
	base := t.TempDir()
	storeDir := filepath.Join(base, "pumble-cli")
	targetPath := filepath.Join(base, "real-profile.json")
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(targetPath, []byte(`{"apiBaseURL":"https://example.com","savedApiKey":"saved"}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Symlink(targetPath, filepath.Join(storeDir, "profile.json")); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	store := NewStore(storeDir, time.Now)
	err := store.ValidateSavedCredentialPermissions()
	if err == nil {
		t.Fatal("ValidateSavedCredentialPermissions() error = nil, want symlink rejection")
	}
	if !strings.Contains(err.Error(), "must not use symlinked paths") {
		t.Fatalf("ValidateSavedCredentialPermissions() error = %q, want symlink message", err.Error())
	}
}

func TestSaveProfileRejectsSymlinkedProfilePath(t *testing.T) {
	base := t.TempDir()
	storeDir := filepath.Join(base, "pumble-cli")
	targetPath := filepath.Join(base, "real-profile.json")
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(targetPath, []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Symlink(targetPath, filepath.Join(storeDir, "profile.json")); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	store := NewStore(storeDir, time.Now)
	err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"})
	if err == nil {
		t.Fatal("SaveProfile() error = nil, want symlink rejection")
	}
	if !strings.Contains(err.Error(), "must not use symlinked paths") {
		t.Fatalf("SaveProfile() error = %q, want symlink message", err.Error())
	}
}

func TestLoadAliasesRejectsSymlinkedAliasCatalog(t *testing.T) {
	base := t.TempDir()
	storeDir := filepath.Join(base, "pumble-cli")
	targetPath := filepath.Join(base, "real-aliases.json")
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(targetPath, []byte(`{"entries":[]}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Symlink(targetPath, filepath.Join(storeDir, "aliases.json")); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	store := NewStore(storeDir, time.Now)
	_, err := store.LoadAliases(context.Background())
	if err == nil {
		t.Fatal("LoadAliases() error = nil, want symlink rejection")
	}
	if !strings.Contains(err.Error(), "must not use symlinked paths") {
		t.Fatalf("LoadAliases() error = %q, want symlink message", err.Error())
	}
}

func TestLoadAliasesRejectsNonRegularAliasCatalog(t *testing.T) {
	base := t.TempDir()
	storeDir := filepath.Join(base, "pumble-cli")
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := syscall.Mkfifo(filepath.Join(storeDir, "aliases.json"), 0o600); err != nil {
		t.Fatalf("Mkfifo() error = %v", err)
	}

	store := NewStore(storeDir, time.Now)
	_, err := store.LoadAliases(context.Background())
	if err == nil {
		t.Fatal("LoadAliases() error = nil, want non-regular-file rejection")
	}
	if !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("LoadAliases() error = %q, want regular-file message", err.Error())
	}
}

func TestSaveProfileRejectsNonRegularExistingProfile(t *testing.T) {
	base := t.TempDir()
	storeDir := filepath.Join(base, "pumble-cli")
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := syscall.Mkfifo(filepath.Join(storeDir, "profile.json"), 0o600); err != nil {
		t.Fatalf("Mkfifo() error = %v", err)
	}

	store := NewStore(storeDir, time.Now)
	err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"})
	if err == nil {
		t.Fatal("SaveProfile() error = nil, want non-regular-file rejection")
	}
	if !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("SaveProfile() error = %q, want regular-file message", err.Error())
	}
}

func TestSaveProfileRejectsSymlinkedConfigDirectory(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real-dir")
	linkDir := filepath.Join(base, "pumble-cli")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	store := NewStore(linkDir, time.Now)
	err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"})
	if err == nil {
		t.Fatal("SaveProfile() error = nil, want symlink rejection")
	}
	if !strings.Contains(err.Error(), "must not use symlinked paths") {
		t.Fatalf("SaveProfile() error = %q, want symlink message", err.Error())
	}
}

func TestValidateSavedCredentialPermissionsRejectsSymlinkedAncestorDirectory(t *testing.T) {
	base := t.TempDir()
	realParent := filepath.Join(base, "real-parent")
	linkParent := filepath.Join(base, "link-parent")
	storeDir := filepath.Join(linkParent, "pumble-cli")
	if err := os.MkdirAll(filepath.Join(realParent, "pumble-cli"), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.Symlink(realParent, linkParent); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "profile.json"), []byte(`{"apiBaseURL":"https://example.com","savedApiKey":"saved"}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := NewStore(storeDir, time.Now)
	err := store.ValidateSavedCredentialPermissions()
	if err == nil {
		t.Fatal("ValidateSavedCredentialPermissions() error = nil, want symlinked ancestor rejection")
	}
	if !strings.Contains(err.Error(), "must not use symlinked paths") {
		t.Fatalf("ValidateSavedCredentialPermissions() error = %q, want symlinked path message", err.Error())
	}
}

func TestSaveProfileRejectsSymlinkedAncestorDirectory(t *testing.T) {
	base := t.TempDir()
	realParent := filepath.Join(base, "real-parent")
	linkParent := filepath.Join(base, "link-parent")
	storeDir := filepath.Join(linkParent, "pumble-cli")
	if err := os.MkdirAll(realParent, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.Symlink(realParent, linkParent); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	store := NewStore(storeDir, time.Now)
	err := store.SaveProfile(context.Background(), auth.Profile{SavedAPIKey: "saved-key"})
	if err == nil {
		t.Fatal("SaveProfile() error = nil, want symlinked ancestor rejection")
	}
	if !strings.Contains(err.Error(), "must not use symlinked paths") {
		t.Fatalf("SaveProfile() error = %q, want symlinked path message", err.Error())
	}
}

func TestSaveAndLoadAliasesPreservesResolutionFields(t *testing.T) {
	base := t.TempDir()
	stampTime := time.Date(2026, time.April, 19, 9, 30, 0, 0, time.UTC)
	store := NewStore(filepath.Join(base, "pumble-cli"), func() time.Time { return stampTime })

	inputCatalog := alias.Catalog{
		Entries: []alias.Entry{
			{
				Alias:           " Ann ",
				Kind:            alias.KindUser,
				CanonicalUserID: "u_1",
				CanonicalEmail:  "ann@example.com",
				DisplayName:     "Ann Morrison",
			},
		},
	}

	if err := store.SaveAliases(context.Background(), inputCatalog); err != nil {
		t.Fatalf("SaveAliases() error = %v", err)
	}

	loadedCatalog, err := store.LoadAliases(context.Background())
	if err != nil {
		t.Fatalf("LoadAliases() error = %v", err)
	}
	if len(loadedCatalog.Entries) != 1 {
		t.Fatalf("LoadAliases() entries = %d, want 1", len(loadedCatalog.Entries))
	}
	entry := loadedCatalog.Entries[0]
	if entry.NormalizedAlias != "ann" {
		t.Fatalf("NormalizedAlias = %q, want %q", entry.NormalizedAlias, "ann")
	}
	if len(entry.ShorthandKeys) != 1 || entry.ShorthandKeys[0] != "ann" {
		t.Fatalf("ShorthandKeys = %v, want [ann]", entry.ShorthandKeys)
	}
	if entry.CreatedAt.IsZero() {
		t.Fatal("CreatedAt is zero, want persisted timestamp")
	}
	if entry.UpdatedAt.IsZero() {
		t.Fatal("UpdatedAt is zero, want persisted timestamp")
	}
	if !entry.CreatedAt.Equal(stampTime) {
		t.Fatalf("CreatedAt = %v, want %v", entry.CreatedAt, stampTime)
	}
	if !entry.UpdatedAt.Equal(stampTime) {
		t.Fatalf("UpdatedAt = %v, want %v", entry.UpdatedAt, stampTime)
	}

	service := alias.Service{}
	resolution := service.Resolve("ann", loadedCatalog.Entries)
	if resolution.Status != "resolved" {
		t.Fatalf("Resolve() status = %q, want resolved", resolution.Status)
	}
	if resolution.Selected.UserID != "u_1" {
		t.Fatalf("Resolve() userID = %q, want %q", resolution.Selected.UserID, "u_1")
	}
}

func TestLoadAliasesBackfillsMissingTimestamps(t *testing.T) {
	base := t.TempDir()
	stampTime := time.Date(2026, time.April, 20, 9, 30, 0, 0, time.UTC)
	store := NewStore(filepath.Join(base, "pumble-cli"), func() time.Time { return stampTime })
	if err := os.MkdirAll(store.Dir(), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(store.AliasesPath(), []byte(`{"entries":[{"alias":"ann","kind":"user","canonicalUserId":"u_1","normalizedAlias":"ann"}]}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	loadedCatalog, err := store.LoadAliases(context.Background())
	if err != nil {
		t.Fatalf("LoadAliases() error = %v", err)
	}
	if len(loadedCatalog.Entries) != 1 {
		t.Fatalf("LoadAliases() entries = %d, want 1", len(loadedCatalog.Entries))
	}
	entry := loadedCatalog.Entries[0]
	if !entry.CreatedAt.Equal(stampTime) {
		t.Fatalf("CreatedAt = %v, want %v", entry.CreatedAt, stampTime)
	}
	if !entry.UpdatedAt.Equal(stampTime) {
		t.Fatalf("UpdatedAt = %v, want %v", entry.UpdatedAt, stampTime)
	}
}

func TestSaveAliasesPreservesUpdatedAtForUntouchedEntries(t *testing.T) {
	base := t.TempDir()
	initialTime := time.Date(2026, time.April, 19, 9, 30, 0, 0, time.UTC)
	store := NewStore(filepath.Join(base, "pumble-cli"), func() time.Time { return initialTime })

	initialCatalog := alias.Catalog{
		Entries: []alias.Entry{
			{
				Alias:           "ann",
				Kind:            alias.KindUser,
				CanonicalEmail:  "ann@example.com",
				DisplayName:     "Ann Morrison",
				CreatedAt:       initialTime,
				UpdatedAt:       initialTime,
				NormalizedAlias: "ann",
				ShorthandKeys:   []string{"ann"},
			},
			{
				Alias:                "bot",
				Kind:                 alias.KindChannel,
				CanonicalChannelName: "bot",
				CreatedAt:            initialTime,
				UpdatedAt:            initialTime,
				NormalizedAlias:      "bot",
			},
		},
	}

	if err := store.SaveAliases(context.Background(), initialCatalog); err != nil {
		t.Fatalf("SaveAliases(initial) error = %v", err)
	}

	laterTime := initialTime.Add(2 * time.Hour)
	store = NewStore(store.Dir(), func() time.Time { return laterTime })
	updatedCatalog := alias.Catalog{
		Entries: []alias.Entry{
			{
				Alias:           "ann",
				Kind:            alias.KindUser,
				CanonicalUserID: "u_123",
				DisplayName:     "Ann Morrison",
				CreatedAt:       initialTime,
				UpdatedAt:       time.Time{},
			},
			{
				Alias:                "bot",
				Kind:                 alias.KindChannel,
				CanonicalChannelName: "bot",
				CreatedAt:            initialTime,
				UpdatedAt:            initialTime,
			},
		},
	}

	if err := store.SaveAliases(context.Background(), updatedCatalog); err != nil {
		t.Fatalf("SaveAliases(updated) error = %v", err)
	}

	loadedCatalog, err := store.LoadAliases(context.Background())
	if err != nil {
		t.Fatalf("LoadAliases() error = %v", err)
	}
	if len(loadedCatalog.Entries) != 2 {
		t.Fatalf("len(Entries) = %d, want 2", len(loadedCatalog.Entries))
	}

	var annEntry alias.Entry
	var botEntry alias.Entry
	for _, entry := range loadedCatalog.Entries {
		switch entry.NormalizedAlias {
		case "ann":
			annEntry = entry
		case "bot":
			botEntry = entry
		}
	}

	if !annEntry.UpdatedAt.Equal(laterTime) {
		t.Fatalf("ann UpdatedAt = %v, want %v", annEntry.UpdatedAt, laterTime)
	}
	if !botEntry.UpdatedAt.Equal(initialTime) {
		t.Fatalf("bot UpdatedAt = %v, want unchanged %v", botEntry.UpdatedAt, initialTime)
	}
}

func TestSaveAliasesPreservesExistingTimestampsForUntouchedEntries(t *testing.T) {
	base := t.TempDir()
	firstTime := time.Date(2026, time.April, 19, 10, 0, 0, 0, time.UTC)
	secondTime := firstTime.Add(2 * time.Hour)
	store := NewStore(filepath.Join(base, "pumble-cli"), func() time.Time { return firstTime })

	inputCatalog := alias.Catalog{
		Entries: []alias.Entry{
			{
				Alias:           "Ann",
				Kind:            alias.KindUser,
				CanonicalUserID: "u_1",
				CreatedAt:       firstTime.Add(-time.Hour),
				UpdatedAt:       firstTime.Add(-30 * time.Minute),
			},
		},
	}

	if err := store.SaveAliases(context.Background(), inputCatalog); err != nil {
		t.Fatalf("SaveAliases() first error = %v", err)
	}

	store = NewStore(store.Dir(), func() time.Time { return secondTime })
	loadedCatalog, err := store.LoadAliases(context.Background())
	if err != nil {
		t.Fatalf("LoadAliases() error = %v", err)
	}
	if len(loadedCatalog.Entries) != 1 {
		t.Fatalf("LoadAliases() entries = %d, want 1", len(loadedCatalog.Entries))
	}
	entry := loadedCatalog.Entries[0]
	if !entry.CreatedAt.Equal(firstTime.Add(-time.Hour)) {
		t.Fatalf("CreatedAt = %v, want %v", entry.CreatedAt, firstTime.Add(-time.Hour))
	}
	if !entry.UpdatedAt.Equal(firstTime.Add(-30 * time.Minute)) {
		t.Fatalf("UpdatedAt after first save = %v, want %v", entry.UpdatedAt, firstTime.Add(-30*time.Minute))
	}

	if err := store.SaveAliases(context.Background(), *loadedCatalog); err != nil {
		t.Fatalf("SaveAliases() second error = %v", err)
	}

	loadedCatalog, err = store.LoadAliases(context.Background())
	if err != nil {
		t.Fatalf("LoadAliases() second error = %v", err)
	}
	entry = loadedCatalog.Entries[0]
	if !entry.CreatedAt.Equal(firstTime.Add(-time.Hour)) {
		t.Fatalf("CreatedAt after second save = %v, want %v", entry.CreatedAt, firstTime.Add(-time.Hour))
	}
	if !entry.UpdatedAt.Equal(firstTime.Add(-30 * time.Minute)) {
		t.Fatalf("UpdatedAt after second save = %v, want unchanged %v", entry.UpdatedAt, firstTime.Add(-30*time.Minute))
	}
}

func TestSaveAliasesRejectsNormalizedCollisions(t *testing.T) {
	base := t.TempDir()
	store := NewStore(filepath.Join(base, "pumble-cli"), time.Now)

	err := store.SaveAliases(context.Background(), alias.Catalog{
		Entries: []alias.Entry{
			{Alias: "Bot", Kind: alias.KindChannel, CanonicalChannelID: "c_1", CanonicalChannelName: "bot"},
			{Alias: " bot ", Kind: alias.KindChannel, CanonicalChannelID: "c_2", CanonicalChannelName: "bot-2"},
		},
	})
	if err == nil {
		t.Fatal("SaveAliases() error = nil, want collision rejection")
	}
	if !strings.Contains(err.Error(), "collision") {
		t.Fatalf("SaveAliases() error = %q, want collision message", err.Error())
	}
}
