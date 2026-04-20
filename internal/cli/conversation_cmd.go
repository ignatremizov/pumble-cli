package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func newConversationCommand(commandContext *CommandContext) *cobra.Command {
	return newNamespaceCommand("conversation", "Discover accessible conversations", commandContext,
		newConversationListCommand(commandContext),
		newConversationLookupCommand(commandContext),
	)
}

func newConversationListCommand(commandContext *CommandContext) *cobra.Command {
	var query string
	var kind string
	var command *cobra.Command

	command = &cobra.Command{
		Use:     "list [--kind <kind>] [--query <text>]",
		Short:   "List visible channels and direct-message conversations",
		Args:    cobra.NoArgs,
		Example: "pumble conversation list --kind all --query bot",
		RunE: func(_ *cobra.Command, _ []string) error {
			if command.Flags().Changed("kind") && strings.TrimSpace(kind) == "" {
				return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "conversation kind is invalid")
			}
			parsedKind, err := discovery.ValidateConversationKind(discovery.ConversationKind(kind))
			if err != nil {
				return err
			}

			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return err
			}

			service := discovery.ConversationService{Repository: client}
			result, err := service.ListConversations(commandContext.Context, discovery.ConversationListRequest{
				Kind:  parsedKind,
				Query: query,
			})
			if err != nil {
				return commandFailure(err, output.ModeInspect, output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, "conversation list", output.ModeInspect, string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&kind, "kind", "all", "Conversation kind filter: channel, dm, dm_group, or all")
	command.Flags().StringVar(&query, "query", "", "Optional case-insensitive conversation filter")
	return command
}

func newConversationLookupCommand(commandContext *CommandContext) *cobra.Command {
	var query string
	var kind string
	var command *cobra.Command

	command = &cobra.Command{
		Use:     "lookup --query <text> [--kind <kind>]",
		Short:   "Look up one visible conversation",
		Args:    cobra.NoArgs,
		Example: "pumble conversation lookup --kind channel --query bot",
		RunE: func(_ *cobra.Command, _ []string) error {
			trimmedQuery := strings.TrimSpace(query)
			if trimmedQuery == "" {
				return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "conversation lookup query is required")
			}
			originalQuery := trimmedQuery
			if command.Flags().Changed("kind") && strings.TrimSpace(kind) == "" {
				return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "conversation kind is invalid")
			}

			parsedKind, err := discovery.ValidateConversationKind(discovery.ConversationKind(kind))
			if err != nil {
				return err
			}
			var resolution *targeting.ResolutionResult
			if aliasResolver, err := newAliasCommandService(commandContext); err == nil {
				resolved, resolveErr := aliasResolver.ResolveTargetInput(commandContext.Context, trimmedQuery)
				if resolveErr != nil {
					return resolveErr
				}
				resolution = &resolved
				switch resolved.Status {
				case targeting.StatusResolved:
					switch resolved.Selected.Kind {
					case targeting.TargetChannel:
						if parsedKind != discovery.ConversationKindAll && parsedKind != discovery.ConversationKindChannel {
							return coreerrors.WithDetails(
								coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "conversation lookup query kind does not match the resolved alias target"),
								map[string]any{"query": trimmedQuery, "kind": string(parsedKind), "resolvedKind": string(resolved.Selected.Kind)},
							)
						}
						if selectedChannelID := strings.TrimSpace(resolved.Selected.ChannelID); selectedChannelID != "" {
							trimmedQuery = selectedChannelID
						} else if selectedChannelName := strings.TrimSpace(resolved.Selected.ChannelName); selectedChannelName != "" {
							trimmedQuery = selectedChannelName
						}
						if parsedKind == discovery.ConversationKindAll {
							parsedKind = discovery.ConversationKindChannel
						}
					case targeting.TargetUser:
						if parsedKind == discovery.ConversationKindChannel {
							return coreerrors.WithDetails(
								coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "conversation lookup query kind does not match the resolved alias target"),
								map[string]any{"query": trimmedQuery, "kind": string(parsedKind), "resolvedKind": string(resolved.Selected.Kind)},
							)
						}
						if selectedUserID := strings.TrimSpace(resolved.Selected.UserID); selectedUserID != "" {
							trimmedQuery = selectedUserID
						} else if selectedEmail := strings.TrimSpace(resolved.Selected.Email); selectedEmail != "" {
							trimmedQuery = selectedEmail
						}
					}
				case targeting.StatusAmbiguous:
					return coreerrors.WithDetails(
						coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "conversation lookup query matched multiple aliases"),
						map[string]any{"query": trimmedQuery, "matches": resolved.Matches},
					)
				case targeting.StatusInvalid:
					return coreerrors.WithDetails(
						coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "conversation lookup query is invalid"),
						map[string]any{"query": trimmedQuery},
					)
				}
			}

			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return err
			}

			service := discovery.ConversationService{Repository: client}
			result, err := service.LookupConversation(commandContext.Context, discovery.ConversationLookupRequest{
				Kind:  parsedKind,
				Query: trimmedQuery,
			})
			if err != nil {
				return commandFailure(err, output.ModeInspect, output.CredentialSourceValue(string(credentials.Source.Kind)))
			}
			result.Query = originalQuery
			result.Resolution = resolution

			return renderCommandResult(commandContext, "conversation lookup", output.ModeInspect, string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&kind, "kind", "all", "Conversation kind filter: channel, dm, dm_group, or all")
	command.Flags().StringVar(&query, "query", "", "Conversation ID, channel name, or participant-text query")
	_ = command.MarkFlagRequired("query")
	return command
}
