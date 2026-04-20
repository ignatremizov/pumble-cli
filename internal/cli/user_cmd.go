package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func newUserCommand(commandContext *CommandContext) *cobra.Command {
	return newNamespaceCommand("user", "Discover accessible users", commandContext,
		newUserListCommand(commandContext),
		newUserLookupCommand(commandContext),
	)
}

func newUserListCommand(commandContext *CommandContext) *cobra.Command {
	var query string

	command := &cobra.Command{
		Use:     "list [--query <text>]",
		Short:   "List visible users",
		Args:    cobra.NoArgs,
		Example: "pumble user list --query ann",
		RunE: func(_ *cobra.Command, _ []string) error {
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return err
			}

			service := discovery.UserService{Repository: client}
			result, err := service.ListUsers(commandContext.Context, discovery.UserListRequest{Query: query})
			if err != nil {
				return commandFailure(err, output.ModeInspect, output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, "user list", output.ModeInspect, string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&query, "query", "", "Optional case-insensitive user filter")
	return command
}

func newUserLookupCommand(commandContext *CommandContext) *cobra.Command {
	var query string

	command := &cobra.Command{
		Use:     "lookup --query <text>",
		Short:   "Look up one visible user",
		Args:    cobra.NoArgs,
		Example: "pumble user lookup --query ann@example.com",
		RunE: func(_ *cobra.Command, _ []string) error {
			trimmedQuery := strings.TrimSpace(query)
			if trimmedQuery == "" {
				return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "user lookup query is required")
			}
			originalQuery := trimmedQuery
			var resolution *targeting.ResolutionResult
			if aliasResolver, err := newAliasCommandService(commandContext); err == nil {
				resolved, resolveErr := aliasResolver.ResolveTargetInput(commandContext.Context, trimmedQuery)
				if resolveErr != nil {
					return resolveErr
				}
				resolution = &resolved
				switch resolved.Status {
				case targeting.StatusResolved:
					if resolved.Selected.Kind != targeting.TargetUser {
						return coreerrors.WithDetails(
							coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "user lookup query must resolve to a user"),
							map[string]any{"query": trimmedQuery, "kind": string(resolved.Selected.Kind)},
						)
					}
					if selectedUserID := strings.TrimSpace(resolved.Selected.UserID); selectedUserID != "" {
						trimmedQuery = selectedUserID
					} else if selectedEmail := strings.TrimSpace(resolved.Selected.Email); selectedEmail != "" {
						trimmedQuery = selectedEmail
					}
				case targeting.StatusAmbiguous:
					return coreerrors.WithDetails(
						coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "user lookup query matched multiple aliases"),
						map[string]any{"query": trimmedQuery, "matches": resolved.Matches},
					)
				case targeting.StatusInvalid:
					return coreerrors.WithDetails(
						coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "user lookup query is invalid"),
						map[string]any{"query": trimmedQuery},
					)
				}
			}

			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return err
			}

			service := discovery.UserService{Repository: client}
			result, err := service.LookupUser(commandContext.Context, discovery.UserLookupRequest{Query: trimmedQuery})
			if err != nil {
				return commandFailure(err, output.ModeInspect, output.CredentialSourceValue(string(credentials.Source.Kind)))
			}
			result.Query = originalQuery
			result.Resolution = finalUserLookupResolution(originalQuery, trimmedQuery, resolution, result)

			return renderCommandResult(commandContext, "user lookup", output.ModeInspect, string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&query, "query", "", "User ID, email, or display-text query")
	_ = command.MarkFlagRequired("query")
	return command
}

func finalUserLookupResolution(
	originalQuery, resolvedQuery string,
	existing *targeting.ResolutionResult,
	result discovery.UserLookupResult,
) *targeting.ResolutionResult {
	if existing != nil && existing.Status != targeting.StatusNotFound {
		return existing
	}
	resolution := &targeting.ResolutionResult{
		Input:            originalQuery,
		InputKind:        "query",
		SelectedInput:    strings.TrimSpace(resolvedQuery),
		ResolutionSource: targeting.SourceLookup,
		Status:           result.Status,
	}
	switch result.Status {
	case targeting.StatusResolved:
		if result.Selected != nil {
			selected := targeting.ResolvedTarget{
				Kind:         targeting.TargetUser,
				WorkspaceID:  strings.TrimSpace(result.Selected.WorkspaceID),
				UserID:       strings.TrimSpace(result.Selected.ID),
				Email:        strings.TrimSpace(result.Selected.Email),
				DisplayLabel: result.Selected.DisplayLabel(),
			}
			resolution.Selected = selected
			resolution.SelectedInput = firstNonEmptyString(selected.UserID, selected.Email, strings.TrimSpace(resolvedQuery))
		}
	case targeting.StatusAmbiguous:
		matches := make([]targeting.ResolvedTarget, 0, len(result.Matches))
		for _, match := range result.Matches {
			matches = append(matches, targeting.ResolvedTarget{
				Kind:         targeting.TargetUser,
				WorkspaceID:  strings.TrimSpace(match.WorkspaceID),
				UserID:       strings.TrimSpace(match.ID),
				Email:        strings.TrimSpace(match.Email),
				DisplayLabel: match.DisplayLabel(),
			})
		}
		resolution.Matches = matches
	}
	return resolution
}
