package configstore

import (
	"context"

	"github.com/ignat/pumble-cli/internal/core/alias"
)

// AliasCatalogStore adapts Store to the alias command use-case boundary.
type AliasCatalogStore struct {
	store *Store
}

// NewAliasCatalogStore wraps one config store for alias catalog reads and writes.
func NewAliasCatalogStore(store *Store) *AliasCatalogStore {
	return &AliasCatalogStore{store: store}
}

// LoadCatalog returns the current persisted alias catalog.
func (catalogStore *AliasCatalogStore) LoadCatalog(ctx context.Context) (alias.Catalog, error) {
	catalog, err := catalogStore.store.LoadAliases(ctx)
	if err != nil {
		return alias.Catalog{}, err
	}
	if catalog == nil {
		return alias.Catalog{}, nil
	}
	return *catalog, nil
}

// SaveCatalog persists one alias catalog with local-only permission enforcement.
func (catalogStore *AliasCatalogStore) SaveCatalog(ctx context.Context, catalog alias.Catalog) error {
	return catalogStore.store.SaveAliases(ctx, catalog)
}
