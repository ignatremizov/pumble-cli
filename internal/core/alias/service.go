package alias

import (
	"sort"
	"strconv"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// Service resolves local alias and shorthand inputs without remote lookups.
type Service struct{}

// Prepare normalizes alias entries and checks for post-normalization collisions.
func (service Service) Prepare(entries []Entry) ([]Entry, error) {
	normalized := make([]Entry, 0, len(entries))
	occupiedKeys := map[string]string{}

	for index, entry := range entries {
		if err := validateEntry(entry); err != nil {
			return nil, err
		}
		entry.NormalizedAlias = NormalizeAliasKey(entry.Alias)
		entry.ShorthandKeys = DeriveShorthandKeys(entry.Kind, entry.DisplayName)
		ownerKey := entry.NormalizedAlias + "#" + strconv.Itoa(index)
		if entry.NormalizedAlias == "" {
			return nil, coreerrors.New(
				coreerrors.CodeAliasInvalid,
				coreerrors.StageResolution,
				"alias entries must contain a non-empty alias value",
			)
		}
		if err := rejectCanonicalAliasKey(entry.NormalizedAlias); err != nil {
			return nil, err
		}
		if err := registerAliasKey(occupiedKeys, entry.NormalizedAlias, ownerKey); err != nil {
			return nil, err
		}
		for _, shorthandKey := range entry.ShorthandKeys {
			if err := rejectCanonicalAliasKey(shorthandKey); err != nil {
				return nil, err
			}
			if err := registerAliasKey(occupiedKeys, shorthandKey, ownerKey); err != nil {
				return nil, err
			}
		}
		normalized = append(normalized, entry)
	}

	return normalized, nil
}

func registerAliasKey(occupiedKeys map[string]string, key, owner string) error {
	if existingOwner, exists := occupiedKeys[key]; exists {
		if existingOwner == owner {
			return nil
		}
		return coreerrors.WithDetails(
			coreerrors.New(
				coreerrors.CodeTargetAmbiguous,
				coreerrors.StageResolution,
				"alias catalog contains a shorthand collision",
			),
			map[string]any{"alias": key},
		)
	}
	occupiedKeys[key] = owner
	return nil
}

func rejectCanonicalAliasKey(key string) error {
	if (targeting.Parser{}).ParseTarget(key).Status != targeting.StatusResolved {
		return nil
	}
	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageResolution, "alias keys must not reuse canonical target syntax"),
		map[string]any{"alias": key},
	)
}

func validateEntry(entry Entry) error {
	switch entry.Kind {
	case KindUser:
		userID := strings.TrimSpace(entry.CanonicalUserID)
		email := strings.TrimSpace(entry.CanonicalEmail)
		if (userID == "") == (email == "") {
			return coreerrors.New(
				coreerrors.CodeAliasInvalid,
				coreerrors.StageResolution,
				"user aliases must include exactly one canonical user ID or email",
			)
		}
		if userID != "" {
			parsed := (targeting.Parser{}).ParseTarget(userID)
			if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetUser || parsed.InputKind != "userId" {
				return coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageResolution, "user aliases must use a canonical user ID")
			}
		}
		if email != "" {
			parsed := (targeting.Parser{}).ParseTarget(email)
			if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetUser || parsed.InputKind != "email" {
				return coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageResolution, "user aliases must use a canonical email")
			}
		}
	case KindChannel:
		channelID := strings.TrimSpace(entry.CanonicalChannelID)
		channelName := strings.TrimSpace(entry.CanonicalChannelName)
		if (channelID == "") == (channelName == "") {
			return coreerrors.New(
				coreerrors.CodeAliasInvalid,
				coreerrors.StageResolution,
				"channel aliases must include exactly one canonical channel ID or channel name",
			)
		}
		if channelID != "" {
			parsed := (targeting.Parser{}).ParseTarget(channelID)
			if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetChannel || parsed.InputKind != "channelId" {
				return coreerrors.New(coreerrors.CodeAliasInvalid, coreerrors.StageResolution, "channel aliases must use a canonical channel ID")
			}
		}
	default:
		return coreerrors.New(
			coreerrors.CodeAliasInvalid,
			coreerrors.StageResolution,
			"alias entries must use a supported kind",
		)
	}

	return nil
}

// Resolve resolves one user-supplied shorthand or alias input.
func (service Service) Resolve(input string, entries []Entry) targeting.ResolutionResult {
	key := NormalizeAliasKey(input)
	result := targeting.ResolutionResult{
		Input:         input,
		InputKind:     "alias",
		SelectedInput: key,
	}
	if key == "" {
		result.Status = targeting.StatusInvalid
		return result
	}

	var direct []Entry
	var shorthand []Entry
	for _, entry := range entries {
		if entry.NormalizedAlias == key {
			direct = append(direct, entry)
		}
		for _, shorthandKey := range entry.ShorthandKeys {
			if shorthandKey == key {
				shorthand = append(shorthand, entry)
			}
		}
	}

	if len(direct) == 1 {
		result.ResolutionSource = targeting.SourceAlias
		result.Status = targeting.StatusResolved
		result.Selected = toResolvedTarget(direct[0])
		result.SelectedInput = canonicalSelectedInput(result.Selected)
		return result
	}
	if len(direct) > 1 {
		result.ResolutionSource = targeting.SourceAlias
		result.Status = targeting.StatusAmbiguous
		result.Matches = toResolvedTargets(direct)
		return result
	}

	if len(shorthand) == 1 {
		result.ResolutionSource = targeting.SourceAlias
		result.Status = targeting.StatusResolved
		result.Selected = toResolvedTarget(shorthand[0])
		result.SelectedInput = canonicalSelectedInput(result.Selected)
		return result
	}
	if len(shorthand) > 1 {
		result.ResolutionSource = targeting.SourceAlias
		result.Status = targeting.StatusAmbiguous
		result.Matches = toResolvedTargets(shorthand)
		return result
	}

	result.ResolutionSource = targeting.SourceAlias
	result.Status = targeting.StatusNotFound
	return result
}

func canonicalSelectedInput(target targeting.ResolvedTarget) string {
	switch target.Kind {
	case targeting.TargetChannel:
		return firstNonEmpty(target.ChannelID, target.ChannelName)
	case targeting.TargetUser:
		return firstNonEmpty(target.UserID, target.Email)
	default:
		return ""
	}
}

func toResolvedTargets(entries []Entry) []targeting.ResolvedTarget {
	targets := make([]targeting.ResolvedTarget, 0, len(entries))
	for _, entry := range entries {
		targets = append(targets, toResolvedTarget(entry))
	}
	sort.Slice(targets, func(i, j int) bool {
		return targets[i].DisplayLabel < targets[j].DisplayLabel
	})
	return targets
}

func toResolvedTarget(entry Entry) targeting.ResolvedTarget {
	target := targeting.ResolvedTarget{
		DisplayLabel: entry.DisplayName,
	}
	switch entry.Kind {
	case KindChannel:
		target.Kind = targeting.TargetChannel
		target.ChannelID = entry.CanonicalChannelID
		target.ChannelName = entry.CanonicalChannelName
		if target.DisplayLabel == "" {
			switch {
			case entry.CanonicalChannelName != "":
				target.DisplayLabel = "#" + entry.CanonicalChannelName
			case entry.CanonicalChannelID != "":
				target.DisplayLabel = entry.CanonicalChannelID
			}
		}
	default:
		target.Kind = targeting.TargetUser
		target.UserID = entry.CanonicalUserID
		target.Email = entry.CanonicalEmail
		if target.DisplayLabel == "" {
			target.DisplayLabel = firstNonEmpty(entry.CanonicalEmail, entry.CanonicalUserID)
		}
	}
	return target
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
