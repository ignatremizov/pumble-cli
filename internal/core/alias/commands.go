package alias

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// CatalogStore describes the alias catalog persistence required by alias commands.
type CatalogStore interface {
	LoadCatalog(ctx context.Context) (Catalog, error)
	SaveCatalog(ctx context.Context, catalog Catalog) error
}

// CommandService owns alias CRUD use cases and shared alias-backed resolution helpers.
type CommandService struct {
	Store   CatalogStore
	Service Service
}

// AddInput captures the required alias add inputs.
type AddInput struct {
	Alias       string
	Kind        Kind
	UserID      string
	Email       string
	ChannelID   string
	ChannelName string
	DisplayName string
}

// UpdateInput captures the alias update inputs.
type UpdateInput struct {
	Alias       string
	NewAlias    string
	Kind        Kind
	UserID      string
	Email       string
	ChannelID   string
	ChannelName string
	DisplayName string
}

// RemoveInput captures the alias remove input.
type RemoveInput struct {
	Alias string
}

// ListResult reports the current alias catalog in a stable order.
type ListResult struct {
	Entries []Entry `json:"entries"`
}

// RenderHuman renders the alias list for terminal use.
func (result ListResult) RenderHuman(w io.Writer) error {
	if len(result.Entries) == 0 {
		_, err := fmt.Fprintln(w, "No aliases saved")
		return err
	}

	for _, entry := range result.Entries {
		if _, err := fmt.Fprintf(w, "%s [%s] -> %s\n", entry.Alias, entry.Kind, renderAliasDestination(entry)); err != nil {
			return err
		}
	}
	return nil
}

// MutationResult reports the changed alias entry.
type MutationResult struct {
	Operation string `json:"operation"`
	Entry     Entry  `json:"entry"`
}

// RenderHuman renders the alias mutation result.
func (result MutationResult) RenderHuman(w io.Writer) error {
	_, err := fmt.Fprintf(
		w,
		"%s alias %s [%s] -> %s\n",
		titleCase(result.Operation),
		result.Entry.Alias,
		result.Entry.Kind,
		renderAliasDestination(result.Entry),
	)
	return err
}

// RemoveResult reports the removed alias entry.
type RemoveResult struct {
	Operation string `json:"operation"`
	Entry     Entry  `json:"entry"`
}

// RenderHuman renders the alias remove result.
func (result RemoveResult) RenderHuman(w io.Writer) error {
	_, err := fmt.Fprintf(
		w,
		"Removed alias %s [%s] -> %s\n",
		result.Entry.Alias,
		result.Entry.Kind,
		renderAliasDestination(result.Entry),
	)
	return err
}

// Add creates one new alias entry.
func (command CommandService) Add(ctx context.Context, input AddInput) (MutationResult, error) {
	entry, err := buildEntry(input.Alias, "", input.Kind, input.UserID, input.Email, input.ChannelID, input.ChannelName, input.DisplayName)
	if err != nil {
		return MutationResult{}, err
	}

	catalog, err := command.loadCatalog(ctx)
	if err != nil {
		return MutationResult{}, err
	}
	if _, existingIndex := findAlias(catalog.Entries, entry.NormalizedAlias); existingIndex >= 0 {
		return MutationResult{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "alias already exists")
	}

	catalog.Entries = append(catalog.Entries, entry)
	sortEntries(catalog.Entries)
	if err := command.saveCatalog(ctx, catalog); err != nil {
		return MutationResult{}, err
	}

	savedEntry, _ := findAlias(catalog.Entries, entry.NormalizedAlias)
	return MutationResult{Operation: "added", Entry: savedEntry}, nil
}

// Update modifies one existing alias entry.
func (command CommandService) Update(ctx context.Context, input UpdateInput) (MutationResult, error) {
	if NormalizeAliasKey(input.Alias) == "" {
		return MutationResult{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "alias is required")
	}
	if input.Kind != "" && hasConflictingUpdateSelectors(input.Kind, input) {
		return MutationResult{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, conflictingSelectorMessage(input.Kind))
	}
	catalog, err := command.loadCatalog(ctx)
	if err != nil {
		return MutationResult{}, err
	}

	normalizedAlias := NormalizeAliasKey(input.Alias)
	existingEntry, existingIndex := findAlias(catalog.Entries, normalizedAlias)
	if existingIndex < 0 {
		return MutationResult{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "alias does not exist")
	}

	targetAlias := input.NewAlias
	if strings.TrimSpace(targetAlias) == "" {
		targetAlias = existingEntry.Alias
	}
	targetNormalizedAlias := NormalizeAliasKey(targetAlias)
	if targetNormalizedAlias != normalizedAlias {
		if _, conflictingIndex := findAlias(catalog.Entries, targetNormalizedAlias); conflictingIndex >= 0 {
			return MutationResult{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "alias already exists")
		}
	}
	targetKind := input.Kind
	if targetKind == "" {
		targetKind = existingEntry.Kind
	}
	if hasConflictingUpdateSelectors(targetKind, input) {
		return MutationResult{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, conflictingSelectorMessage(targetKind))
	}
	userID, email := updatedUserIdentifiers(existingEntry, targetKind, input)
	channelID, channelName := updatedChannelIdentifiers(existingEntry, targetKind, input)
	displayName := chooseUpdatedValue(input.DisplayName, existingEntry.DisplayName)

	updatedEntry, err := buildEntry(targetAlias, existingEntry.Alias, targetKind, userID, email, channelID, channelName, displayName)
	if err != nil {
		return MutationResult{}, err
	}
	updatedEntry.CreatedAt = existingEntry.CreatedAt
	if aliasEntriesEqualIgnoringTimestamps(existingEntry, updatedEntry) {
		updatedEntry.UpdatedAt = existingEntry.UpdatedAt
	}

	catalog.Entries[existingIndex] = updatedEntry
	sortEntries(catalog.Entries)
	if err := command.saveCatalog(ctx, catalog); err != nil {
		return MutationResult{}, err
	}

	savedEntry, _ := findAlias(catalog.Entries, updatedEntry.NormalizedAlias)
	return MutationResult{Operation: "updated", Entry: savedEntry}, nil
}

// List returns the current alias catalog sorted by normalized alias.
func (command CommandService) List(ctx context.Context) (ListResult, error) {
	catalog, err := command.loadCatalog(ctx)
	if err != nil {
		return ListResult{}, err
	}

	sortEntries(catalog.Entries)
	return ListResult{Entries: slices.Clone(catalog.Entries)}, nil
}

// Remove deletes one existing alias entry.
func (command CommandService) Remove(ctx context.Context, input RemoveInput) (RemoveResult, error) {
	if NormalizeAliasKey(input.Alias) == "" {
		return RemoveResult{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "alias is required")
	}
	catalog, err := command.loadCatalog(ctx)
	if err != nil {
		return RemoveResult{}, err
	}

	entry, index := findAlias(catalog.Entries, NormalizeAliasKey(input.Alias))
	if index < 0 {
		return RemoveResult{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "alias does not exist")
	}

	catalog.Entries = append(catalog.Entries[:index], catalog.Entries[index+1:]...)
	if err := command.saveCatalog(ctx, catalog); err != nil {
		return RemoveResult{}, err
	}

	return RemoveResult{Operation: "removed", Entry: entry}, nil
}

// ResolveTargetInput resolves canonical target inputs before attempting alias lookup.
func (command CommandService) ResolveTargetInput(ctx context.Context, input string) (targeting.ResolutionResult, error) {
	canonical := targeting.Parser{}.ParseTarget(input)
	if canonical.Status != targeting.StatusNotFound {
		return canonical, nil
	}

	catalog, err := command.loadCatalog(ctx)
	if err != nil {
		return targeting.ResolutionResult{}, err
	}

	return command.Service.Resolve(input, catalog.Entries), nil
}

func (command CommandService) loadCatalog(ctx context.Context) (Catalog, error) {
	if command.Store == nil {
		return Catalog{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "alias catalog store is required")
	}

	catalog, err := command.Store.LoadCatalog(ctx)
	if err != nil {
		return Catalog{}, remapAliasCommandError(err)
	}
	return catalog, nil
}

func (command CommandService) saveCatalog(ctx context.Context, catalog Catalog) error {
	if command.Store == nil {
		return coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "alias catalog store is required")
	}
	if err := command.Store.SaveCatalog(ctx, catalog); err != nil {
		return remapAliasCommandError(err)
	}
	return nil
}

func buildEntry(aliasValue, _ string, kind Kind, userID, email, channelID, channelName, displayName string) (Entry, error) {
	entry := Entry{
		Alias:                strings.TrimSpace(aliasValue),
		NormalizedAlias:      NormalizeAliasKey(aliasValue),
		Kind:                 kind,
		CanonicalUserID:      strings.TrimSpace(userID),
		CanonicalEmail:       strings.TrimSpace(email),
		CanonicalChannelID:   strings.TrimSpace(channelID),
		CanonicalChannelName: normalizeChannelNameSelector(channelName),
		DisplayName:          strings.TrimSpace(displayName),
	}

	if entry.Alias == "" {
		return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "alias is required")
	}
	if (targeting.Parser{}).ParseTarget(entry.Alias).Status == targeting.StatusResolved {
		return Entry{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "alias keys must not reuse canonical target syntax"),
			map[string]any{"alias": entry.Alias},
		)
	}
	if entry.Kind == "" {
		return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "alias kind is required")
	}

	switch entry.Kind {
	case KindUser:
		if entry.CanonicalChannelID != "" || entry.CanonicalChannelName != "" {
			return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "user aliases do not accept channel selectors")
		}
		if !exactlyOneNonEmpty(entry.CanonicalUserID, entry.CanonicalEmail) {
			return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "user aliases require exactly one of --user-id or --email")
		}
		if entry.CanonicalUserID != "" {
			parsed := (targeting.Parser{}).ParseTarget(entry.CanonicalUserID)
			if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetUser || parsed.InputKind != "userId" {
				return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "user aliases require a canonical user ID")
			}
		}
		if entry.CanonicalEmail != "" {
			parsed := (targeting.Parser{}).ParseTarget(entry.CanonicalEmail)
			if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetUser || parsed.InputKind != "email" {
				return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "user aliases require a canonical email")
			}
		}
	case KindChannel:
		if entry.CanonicalUserID != "" || entry.CanonicalEmail != "" {
			return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "channel aliases do not accept user selectors")
		}
		if !exactlyOneNonEmpty(entry.CanonicalChannelID, entry.CanonicalChannelName) {
			return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "channel aliases require exactly one of --channel-id or --channel-name")
		}
		if entry.CanonicalChannelID != "" {
			parsed := (targeting.Parser{}).ParseTarget(entry.CanonicalChannelID)
			if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetChannel || parsed.InputKind != "channelId" {
				return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "channel aliases require a canonical channel ID")
			}
		}
	default:
		return Entry{}, coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageConfig, "alias kind must be user or channel")
	}

	return entry, nil
}

func chooseUpdatedValue(candidate, existing string) string {
	if strings.TrimSpace(candidate) == "" {
		return existing
	}
	return strings.TrimSpace(candidate)
}

func updatedUserIdentifiers(existingEntry Entry, targetKind Kind, input UpdateInput) (string, string) {
	if targetKind != KindUser {
		return "", ""
	}
	if strings.TrimSpace(input.UserID) != "" {
		return strings.TrimSpace(input.UserID), ""
	}
	if strings.TrimSpace(input.Email) != "" {
		return "", strings.TrimSpace(input.Email)
	}
	return existingEntry.CanonicalUserID, existingEntry.CanonicalEmail
}

func updatedChannelIdentifiers(existingEntry Entry, targetKind Kind, input UpdateInput) (string, string) {
	if targetKind != KindChannel {
		return "", ""
	}
	if strings.TrimSpace(input.ChannelID) != "" {
		return strings.TrimSpace(input.ChannelID), ""
	}
	if strings.TrimSpace(input.ChannelName) != "" {
		return "", normalizeChannelNameSelector(input.ChannelName)
	}
	return existingEntry.CanonicalChannelID, existingEntry.CanonicalChannelName
}

func normalizeChannelNameSelector(value string) string {
	return strings.TrimPrefix(strings.TrimSpace(value), "#")
}

func exactlyOneNonEmpty(left, right string) bool {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	return (left == "") != (right == "")
}

func findAlias(entries []Entry, normalizedAlias string) (Entry, int) {
	for index, entry := range entries {
		if entry.NormalizedAlias == normalizedAlias {
			return entry, index
		}
	}
	return Entry{}, -1
}

func sortEntries(entries []Entry) {
	slices.SortFunc(entries, func(left, right Entry) int {
		if left.NormalizedAlias == right.NormalizedAlias {
			return strings.Compare(left.Alias, right.Alias)
		}
		return strings.Compare(left.NormalizedAlias, right.NormalizedAlias)
	})
}

func remapAliasCommandError(err error) error {
	appErr := coreerrors.ToError(err)
	if appErr == nil {
		return err
	}
	if appErr.Stage == coreerrors.StageResolution {
		return coreerrors.WithDetails(
			coreerrors.Wrap(appErr.Code, coreerrors.StageConfig, appErr.Message, appErr.Cause),
			appErr.Details,
		)
	}
	return err
}

func hasConflictingUpdateSelectors(kind Kind, input UpdateInput) bool {
	switch kind {
	case KindUser:
		return (strings.TrimSpace(input.UserID) != "" && strings.TrimSpace(input.Email) != "") ||
			strings.TrimSpace(input.ChannelID) != "" ||
			strings.TrimSpace(input.ChannelName) != ""
	case KindChannel:
		return (strings.TrimSpace(input.ChannelID) != "" && strings.TrimSpace(input.ChannelName) != "") ||
			strings.TrimSpace(input.UserID) != "" ||
			strings.TrimSpace(input.Email) != ""
	default:
		return false
	}
}

func conflictingSelectorMessage(kind Kind) string {
	switch kind {
	case KindChannel:
		return "channel aliases require exactly one of --channel-id or --channel-name"
	default:
		return "user aliases require exactly one of --user-id or --email"
	}
}

func renderAliasDestination(entry Entry) string {
	switch entry.Kind {
	case KindChannel:
		if entry.CanonicalChannelID != "" {
			return entry.CanonicalChannelID
		}
		return "#" + entry.CanonicalChannelName
	default:
		if entry.CanonicalUserID != "" {
			return entry.CanonicalUserID
		}
		return entry.CanonicalEmail
	}
}

func titleCase(value string) string {
	if value == "" {
		return ""
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func aliasEntriesEqualIgnoringTimestamps(left, right Entry) bool {
	if left.Alias != right.Alias ||
		left.NormalizedAlias != right.NormalizedAlias ||
		left.Kind != right.Kind ||
		left.CanonicalUserID != right.CanonicalUserID ||
		left.CanonicalEmail != right.CanonicalEmail ||
		left.CanonicalChannelID != right.CanonicalChannelID ||
		left.CanonicalChannelName != right.CanonicalChannelName ||
		left.DisplayName != right.DisplayName {
		return false
	}

	return true
}
