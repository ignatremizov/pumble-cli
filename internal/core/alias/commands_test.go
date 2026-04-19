package alias_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/alias"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type memoryCatalogStore struct {
	catalog alias.Catalog
}

func (store *memoryCatalogStore) LoadCatalog(context.Context) (alias.Catalog, error) {
	return store.catalog, nil
}

func (store *memoryCatalogStore) SaveCatalog(_ context.Context, catalog alias.Catalog) error {
	store.catalog = catalog
	return nil
}

func TestCommandServiceAddUpdateListRemove(t *testing.T) {
	t.Parallel()

	store := &memoryCatalogStore{}
	service := alias.CommandService{Store: store}

	added, err := service.Add(context.Background(), alias.AddInput{
		Alias:       "ann",
		Kind:        alias.KindUser,
		Email:       "ann@example.com",
		DisplayName: "Ann Morrison",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if added.Entry.NormalizedAlias != "ann" {
		t.Fatalf("NormalizedAlias = %q, want %q", added.Entry.NormalizedAlias, "ann")
	}

	updated, err := service.Update(context.Background(), alias.UpdateInput{
		Alias:       "ann",
		NewAlias:    "ann-m",
		DisplayName: "Ann M",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Entry.Alias != "ann-m" {
		t.Fatalf("Alias = %q, want %q", updated.Entry.Alias, "ann-m")
	}

	listed, err := service.List(context.Background())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(listed.Entries) != 1 {
		t.Fatalf("len(Entries) = %d, want 1", len(listed.Entries))
	}

	removed, err := service.Remove(context.Background(), alias.RemoveInput{Alias: "ann-m"})
	if err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if removed.Entry.Alias != "ann-m" {
		t.Fatalf("removed alias = %q, want %q", removed.Entry.Alias, "ann-m")
	}
}

func TestCommandServiceResolveTargetInputPrefersCanonicalOverAlias(t *testing.T) {
	t.Parallel()

	store := &memoryCatalogStore{
		catalog: alias.Catalog{
			Entries: []alias.Entry{
				{
					Alias:           "u_123",
					NormalizedAlias: "u_123",
					Kind:            alias.KindUser,
					CanonicalEmail:  "alias@example.com",
				},
			},
		},
	}
	service := alias.CommandService{Store: store}

	result, err := service.ResolveTargetInput(context.Background(), "u_123")
	if err != nil {
		t.Fatalf("ResolveTargetInput() error = %v", err)
	}
	if result.ResolutionSource != targeting.SourceCanonical {
		t.Fatalf("ResolutionSource = %q, want %q", result.ResolutionSource, targeting.SourceCanonical)
	}
	if result.Selected.UserID != "u_123" {
		t.Fatalf("Selected.UserID = %q, want %q", result.Selected.UserID, "u_123")
	}
}

func TestCommandServiceUpdateReplacesUserCanonicalIdentifierForm(t *testing.T) {
	t.Parallel()

	store := &memoryCatalogStore{
		catalog: alias.Catalog{
			Entries: []alias.Entry{{
				Alias:           "ann",
				NormalizedAlias: "ann",
				Kind:            alias.KindUser,
				CanonicalEmail:  "ann@example.com",
			}},
		},
	}
	service := alias.CommandService{Store: store}

	updated, err := service.Update(context.Background(), alias.UpdateInput{
		Alias:  "ann",
		UserID: "u_123",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Entry.CanonicalUserID != "u_123" {
		t.Fatalf("CanonicalUserID = %q, want %q", updated.Entry.CanonicalUserID, "u_123")
	}
	if updated.Entry.CanonicalEmail != "" {
		t.Fatalf("CanonicalEmail = %q, want empty", updated.Entry.CanonicalEmail)
	}
}

func TestCommandServiceUpdateReplacesChannelCanonicalIdentifierForm(t *testing.T) {
	t.Parallel()

	store := &memoryCatalogStore{
		catalog: alias.Catalog{
			Entries: []alias.Entry{{
				Alias:                "bot",
				NormalizedAlias:      "bot",
				Kind:                 alias.KindChannel,
				CanonicalChannelName: "bot",
			}},
		},
	}
	service := alias.CommandService{Store: store}

	updated, err := service.Update(context.Background(), alias.UpdateInput{
		Alias:     "bot",
		ChannelID: "c_123",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Entry.CanonicalChannelID != "c_123" {
		t.Fatalf("CanonicalChannelID = %q, want %q", updated.Entry.CanonicalChannelID, "c_123")
	}
	if updated.Entry.CanonicalChannelName != "" {
		t.Fatalf("CanonicalChannelName = %q, want empty", updated.Entry.CanonicalChannelName)
	}
}

func TestCommandServiceUpdatePreservesCreatedAtAndAdvancesUpdatedAt(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	store := configstore.NewStore(filepath.Join(base, "pumble-cli"), func() time.Time {
		return time.Unix(100, 0).UTC()
	})
	command := alias.CommandService{
		Store:   configstore.NewAliasCatalogStore(store),
		Service: alias.Service{},
	}

	added, err := command.Add(context.Background(), alias.AddInput{
		Alias:       "ann",
		Kind:        alias.KindUser,
		Email:       "ann@example.com",
		DisplayName: "Ann Morrison",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	createdAt := added.Entry.CreatedAt
	updatedAt := added.Entry.UpdatedAt

	store = configstore.NewStore(store.Dir(), func() time.Time {
		return time.Unix(200, 0).UTC()
	})
	command = alias.CommandService{
		Store:   configstore.NewAliasCatalogStore(store),
		Service: alias.Service{},
	}

	updated, err := command.Update(context.Background(), alias.UpdateInput{
		Alias:  "ann",
		UserID: "u_123",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if !updated.Entry.CreatedAt.Equal(createdAt) {
		t.Fatalf("CreatedAt = %v, want %v", updated.Entry.CreatedAt, createdAt)
	}
	if !updated.Entry.UpdatedAt.After(updatedAt) {
		t.Fatalf("UpdatedAt = %v, want later than %v", updated.Entry.UpdatedAt, updatedAt)
	}
}

func TestCommandServiceUpdateDuplicateRenameFailsWithAliasValidationError(t *testing.T) {
	t.Parallel()

	store := &memoryCatalogStore{
		catalog: alias.Catalog{
			Entries: []alias.Entry{
				{Alias: "ann", NormalizedAlias: "ann", Kind: alias.KindUser, CanonicalEmail: "ann@example.com"},
				{Alias: "bob", NormalizedAlias: "bob", Kind: alias.KindUser, CanonicalEmail: "bob@example.com"},
			},
		},
	}
	service := alias.CommandService{Store: store}

	_, err := service.Update(context.Background(), alias.UpdateInput{
		Alias:    "ann",
		NewAlias: "bob",
	})
	if err == nil {
		t.Fatal("Update() error = nil, want duplicate rename rejection")
	}

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeAliasInvalid {
		t.Fatalf("error.code = %q, want %q", appErr.Code, coreerrors.CodeAliasInvalid)
	}
	if appErr.Stage != coreerrors.StageConfig {
		t.Fatalf("error.stage = %q, want %q", appErr.Stage, coreerrors.StageConfig)
	}
	if appErr.Message != "alias already exists" {
		t.Fatalf("error.message = %q, want %q", appErr.Message, "alias already exists")
	}
}

func TestCommandServiceUpdateRequiresAliasBeforeCatalogIO(t *testing.T) {
	t.Parallel()

	service := alias.CommandService{Store: &memoryCatalogStore{}}
	_, err := service.Update(context.Background(), alias.UpdateInput{Alias: "   "})
	if err == nil {
		t.Fatal("Update() error = nil, want missing alias rejection")
	}
}

func TestCommandServiceRemoveRequiresAliasBeforeCatalogIO(t *testing.T) {
	t.Parallel()

	service := alias.CommandService{Store: &memoryCatalogStore{}}
	_, err := service.Remove(context.Background(), alias.RemoveInput{Alias: "   "})
	if err == nil {
		t.Fatal("Remove() error = nil, want missing alias rejection")
	}
}

func TestCommandServiceNoOpUpdatePreservesUpdatedAt(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	store := configstore.NewStore(filepath.Join(base, "pumble-cli"), func() time.Time {
		return time.Unix(100, 0).UTC()
	})
	command := alias.CommandService{
		Store:   configstore.NewAliasCatalogStore(store),
		Service: alias.Service{},
	}

	added, err := command.Add(context.Background(), alias.AddInput{
		Alias:       "ann",
		Kind:        alias.KindUser,
		Email:       "ann@example.com",
		DisplayName: "Ann Morrison",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	store = configstore.NewStore(store.Dir(), func() time.Time {
		return time.Unix(200, 0).UTC()
	})
	command = alias.CommandService{
		Store:   configstore.NewAliasCatalogStore(store),
		Service: alias.Service{},
	}

	updated, err := command.Update(context.Background(), alias.UpdateInput{
		Alias: "ann",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if !updated.Entry.UpdatedAt.Equal(added.Entry.UpdatedAt) {
		t.Fatalf("UpdatedAt = %v, want unchanged %v", updated.Entry.UpdatedAt, added.Entry.UpdatedAt)
	}
}

func TestCommandServiceUpdateRejectsConflictingUserSelectors(t *testing.T) {
	t.Parallel()

	store := &memoryCatalogStore{
		catalog: alias.Catalog{
			Entries: []alias.Entry{{Alias: "ann", NormalizedAlias: "ann", Kind: alias.KindUser, CanonicalEmail: "ann@example.com"}},
		},
	}
	service := alias.CommandService{Store: store}

	_, err := service.Update(context.Background(), alias.UpdateInput{
		Alias:  "ann",
		UserID: "u_123",
		Email:  "ann@example.com",
	})
	if err == nil {
		t.Fatal("Update() error = nil, want conflicting selector rejection")
	}
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeAliasInvalid || appErr.Stage != coreerrors.StageConfig {
		t.Fatalf("error = %#v, want alias_invalid/config", appErr)
	}
}

func TestCommandServiceUpdateRejectsConflictingChannelSelectors(t *testing.T) {
	t.Parallel()

	store := &memoryCatalogStore{
		catalog: alias.Catalog{
			Entries: []alias.Entry{{Alias: "bot", NormalizedAlias: "bot", Kind: alias.KindChannel, CanonicalChannelName: "bot"}},
		},
	}
	service := alias.CommandService{Store: store}

	_, err := service.Update(context.Background(), alias.UpdateInput{
		Alias:       "bot",
		ChannelID:   "c_123",
		ChannelName: "bot",
	})
	if err == nil {
		t.Fatal("Update() error = nil, want conflicting selector rejection")
	}
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeAliasInvalid || appErr.Stage != coreerrors.StageConfig {
		t.Fatalf("error = %#v, want alias_invalid/config", appErr)
	}
}

func TestCommandServiceAddRejectsCrossKindSelectors(t *testing.T) {
	t.Parallel()

	service := alias.CommandService{Store: &memoryCatalogStore{}}

	_, err := service.Add(context.Background(), alias.AddInput{
		Alias:     "bot",
		Kind:      alias.KindChannel,
		ChannelID: "c_123",
		UserID:    "u_123",
	})
	if err == nil {
		t.Fatal("Add() error = nil, want cross-kind selector rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeAliasInvalid, coreerrors.StageConfig)
}

func TestCommandServiceUpdateRejectsCrossKindSelectors(t *testing.T) {
	t.Parallel()

	store := &memoryCatalogStore{
		catalog: alias.Catalog{
			Entries: []alias.Entry{{Alias: "bot", NormalizedAlias: "bot", Kind: alias.KindChannel, CanonicalChannelName: "bot"}},
		},
	}
	service := alias.CommandService{Store: store}

	_, err := service.Update(context.Background(), alias.UpdateInput{
		Alias:     "bot",
		Kind:      alias.KindChannel,
		ChannelID: "c_123",
		Email:     "ann@example.com",
	})
	if err == nil {
		t.Fatal("Update() error = nil, want cross-kind selector rejection")
	}
	_ = assertAppError(t, err, coreerrors.CodeAliasInvalid, coreerrors.StageConfig)
}

func assertAppError(t *testing.T, err error, wantCode coreerrors.Code, wantStage coreerrors.Stage) *coreerrors.Error {
	t.Helper()

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != wantCode {
		t.Fatalf("code = %q, want %q", appErr.Code, wantCode)
	}
	if appErr.Stage != wantStage {
		t.Fatalf("stage = %q, want %q", appErr.Stage, wantStage)
	}
	return appErr
}
