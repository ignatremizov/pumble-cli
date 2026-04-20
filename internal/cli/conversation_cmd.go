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
			result.Resolution = finalConversationLookupResolution(originalQuery, trimmedQuery, resolution, result)

			return renderCommandResult(commandContext, "conversation lookup", output.ModeInspect, string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&kind, "kind", "all", "Conversation kind filter: channel, dm, dm_group, or all")
	command.Flags().StringVar(&query, "query", "", "Conversation ID, channel name, or participant-text query")
	_ = command.MarkFlagRequired("query")
	return command
}

func finalConversationLookupResolution(
	originalQuery, resolvedQuery string,
	existing *targeting.ResolutionResult,
	result discovery.ConversationLookupResult,
) *targeting.ResolutionResult {
	resolution := baseLookupResolution(existing, originalQuery, resolvedQuery)
	resolution.Status = result.Status
	resolution.Selected = targeting.ResolvedTarget{}
	resolution.Matches = nil
	switch result.Status {
	case targeting.StatusResolved:
		if result.Selected != nil {
			selected := targeting.ResolvedTarget{
				WorkspaceID:    strings.TrimSpace(result.Selected.WorkspaceID),
				ConversationID: strings.TrimSpace(result.Selected.ConversationID),
				DisplayLabel:   strings.TrimSpace(result.Selected.DisplayLabel),
				Participants:   append([]targeting.ParticipantRef(nil), result.Selected.Participants...),
			}
			switch result.Selected.Kind {
			case discovery.ConversationKindChannel:
				selected.Kind = targeting.TargetChannel
				selected.ChannelID = strings.TrimSpace(result.Selected.ChannelID)
				selected.ChannelName = strings.TrimSpace(result.Selected.ChannelName)
				resolution.SelectedInput = firstNonEmptyString(selected.ChannelID, selected.ChannelName, strings.TrimSpace(resolvedQuery))
			case discovery.ConversationKindDM:
				selected.Kind = targeting.TargetDM
			case discovery.ConversationKindDMGroup:
				selected.Kind = targeting.TargetDMGroup
			}
			resolution.Selected = selected
		}
	case targeting.StatusAmbiguous:
		matches := make([]targeting.ResolvedTarget, 0, len(result.Matches))
		for _, match := range result.Matches {
			target := targeting.ResolvedTarget{
				WorkspaceID:    strings.TrimSpace(match.WorkspaceID),
				ConversationID: strings.TrimSpace(match.ConversationID),
				DisplayLabel:   strings.TrimSpace(match.DisplayLabel),
				Participants:   append([]targeting.ParticipantRef(nil), match.Participants...),
			}
			switch match.Kind {
			case discovery.ConversationKindChannel:
				target.Kind = targeting.TargetChannel
				target.ChannelID = strings.TrimSpace(match.ChannelID)
				target.ChannelName = strings.TrimSpace(match.ChannelName)
			case discovery.ConversationKindDM:
				target.Kind = targeting.TargetDM
			case discovery.ConversationKindDMGroup:
				target.Kind = targeting.TargetDMGroup
			}
			matches = append(matches, target)
		}
		resolution.Matches = matches
	default:
		resolution.SelectedInput = strings.TrimSpace(resolvedQuery)
	}
	return resolution
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func baseLookupResolution(existing *targeting.ResolutionResult, originalQuery, resolvedQuery string) *targeting.ResolutionResult {
	if existing != nil {
		resolution := *existing
		resolution.Input = originalQuery
		resolution.SelectedInput = strings.TrimSpace(resolvedQuery)
		return &resolution
	}
	return &targeting.ResolutionResult{
		Input:            originalQuery,
		InputKind:        "query",
		SelectedInput:    strings.TrimSpace(resolvedQuery),
		ResolutionSource: targeting.SourceLookup,
	}
}
