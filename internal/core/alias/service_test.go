package alias_test

import (
	"testing"
	"time"

	"github.com/ignat/pumble-cli/internal/core/alias"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func TestServiceResolveDirectAlias(t *testing.T) {
	t.Parallel()

	service := alias.Service{}
	entries, err := service.Prepare([]alias.Entry{
		{Alias: " Ann ", Kind: alias.KindUser, CanonicalUserID: "u_1", CanonicalEmail: "ann@example.com", DisplayName: "Ann Morrison"},
	})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}

	got := service.Resolve("ann", entries)
	if got.Status != targeting.StatusResolved {
		t.Fatalf("Resolve() status = %q, want %q", got.Status, targeting.StatusResolved)
	}
	if got.Selected.UserID != "u_1" {
		t.Fatalf("Resolve() userID = %q, want %q", got.Selected.UserID, "u_1")
	}
}

func TestServiceResolveUniqueShorthand(t *testing.T) {
	t.Parallel()

	service := alias.Service{}
	entries, err := service.Prepare([]alias.Entry{
		{Alias: "ann-m", Kind: alias.KindUser, CanonicalUserID: "u_1", CanonicalEmail: "ann.m@example.com", DisplayName: "Ann Morrison"},
	})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}

	got := service.Resolve("ann", entries)
	if got.Status != targeting.StatusResolved {
		t.Fatalf("Resolve() status = %q, want %q", got.Status, targeting.StatusResolved)
	}
	if got.Selected.UserID != "u_1" {
		t.Fatalf("Resolve() userID = %q, want %q", got.Selected.UserID, "u_1")
	}
}

func TestServicePrepareRejectsNormalizedCollision(t *testing.T) {
	t.Parallel()

	service := alias.Service{}
	_, err := service.Prepare([]alias.Entry{
		{Alias: "Bot", Kind: alias.KindChannel, CanonicalChannelID: "c_1", CanonicalChannelName: "bot"},
		{Alias: " bot ", Kind: alias.KindChannel, CanonicalChannelID: "c_2", CanonicalChannelName: "bot-2"},
	})
	if err == nil {
		t.Fatal("Prepare() error = nil, want collision error")
	}
}

func TestServicePrepareRejectsShorthandToShorthandCollision(t *testing.T) {
	t.Parallel()

	service := alias.Service{}
	_, err := service.Prepare([]alias.Entry{
		{Alias: "ann-m", Kind: alias.KindUser, CanonicalUserID: "u_1", CanonicalEmail: "ann.m@example.com", DisplayName: "Ann Morrison"},
		{Alias: "ann-t", Kind: alias.KindUser, CanonicalUserID: "u_2", CanonicalEmail: "ann.t@example.com", DisplayName: "Ann Taylor"},
	})
	if err == nil {
		t.Fatal("Prepare() error = nil, want shorthand collision error")
	}
}

func TestServicePrepareRejectsShorthandToAliasCollision(t *testing.T) {
	t.Parallel()

	service := alias.Service{}
	_, err := service.Prepare([]alias.Entry{
		{Alias: "ann", Kind: alias.KindUser, CanonicalUserID: "u_1", CanonicalEmail: "ann@example.com", DisplayName: "Ann Primary"},
		{Alias: "ann-m", Kind: alias.KindUser, CanonicalUserID: "u_2", CanonicalEmail: "ann.m@example.com", DisplayName: "Ann Morrison"},
	})
	if err == nil {
		t.Fatal("Prepare() error = nil, want shorthand-vs-alias collision error")
	}
}

func TestServicePrepareRejectsUnsupportedKind(t *testing.T) {
	t.Parallel()

	service := alias.Service{}
	_, err := service.Prepare([]alias.Entry{
		{Alias: "bogus", Kind: alias.Kind("bogus")},
	})
	if err == nil {
		t.Fatal("Prepare() error = nil, want invalid kind error")
	}
}

func TestServicePrepareRejectsUserWithoutCanonicalTarget(t *testing.T) {
	t.Parallel()

	service := alias.Service{}
	_, err := service.Prepare([]alias.Entry{
		{Alias: "bad-user", Kind: alias.KindUser},
	})
	if err == nil {
		t.Fatal("Prepare() error = nil, want missing user target error")
	}
}

func TestServicePrepareRejectsChannelWithoutCanonicalTarget(t *testing.T) {
	t.Parallel()

	service := alias.Service{}
	_, err := service.Prepare([]alias.Entry{
		{Alias: "bad-channel", Kind: alias.KindChannel},
	})
	if err == nil {
		t.Fatal("Prepare() error = nil, want missing channel target error")
	}
}

func TestServicePreparePreservesExistingTimestamps(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, time.April, 18, 12, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Hour)
	service := alias.Service{}
	entries, err := service.Prepare([]alias.Entry{
		{
			Alias:           "Ann",
			Kind:            alias.KindUser,
			CanonicalUserID: "u_1",
			CreatedAt:       createdAt,
			UpdatedAt:       updatedAt,
		},
	})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("Prepare() entries = %d, want 1", len(entries))
	}
	if !entries[0].CreatedAt.Equal(createdAt) {
		t.Fatalf("CreatedAt = %v, want %v", entries[0].CreatedAt, createdAt)
	}
	if !entries[0].UpdatedAt.Equal(updatedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", entries[0].UpdatedAt, updatedAt)
	}
}
