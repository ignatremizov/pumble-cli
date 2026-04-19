package cli

import (
	"context"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/alias"
	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func newMessageCommand(commandContext *CommandContext) *cobra.Command {
	return newNamespaceCommand("message", "Inspect and mutate messages", commandContext,
		newMessageSendDMCommand(commandContext),
		newMessageSendDMGroupCommand(commandContext),
		newMessageSendChannelCommand(commandContext),
		newMessageHistoryCommand(commandContext),
		newMessageSearchCommand(commandContext),
		newMessageReplyCommand(commandContext),
		newMessageEditCommand(commandContext),
		newMessageDeleteCommand(commandContext),
	)
}

func newMessageSendDMCommand(commandContext *CommandContext) *cobra.Command {
	var email string
	var userID string
	var target string
	var text string

	command := &cobra.Command{
		Use:     "send-dm",
		Short:   "Send one direct message",
		Args:    cobra.NoArgs,
		Example: "pumble message send-dm --target ann --text 'hi @AnnMorrison'",
		RunE: func(_ *cobra.Command, _ []string) error {
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			aliasResolver, err := newAliasCommandService(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			service := messaging.DirectMessageService{
				Repository: client,
				Targets:    aliasResolver,
			}
			result, err := service.Send(commandContext.Context, messaging.DirectMessageRequest{
				Recipient: messaging.DirectMessageSelector{
					Email:  email,
					UserID: userID,
					Target: target,
				},
				Text:    text,
				Preview: commandContext.Options.Preview,
			})
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, "message send-dm", sendMode(commandContext), string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&email, "email", "", "Canonical recipient email")
	command.Flags().StringVar(&userID, "user-id", "", "Canonical recipient user ID")
	command.Flags().StringVar(&target, "target", "", "Canonical or alias-backed recipient target")
	command.Flags().StringVar(&text, "text", "", "Message body")
	_ = command.MarkFlagRequired("text")
	return command
}

func newMessageSendDMGroupCommand(commandContext *CommandContext) *cobra.Command {
	var emails []string
	var userIDs []string
	var text string

	command := &cobra.Command{
		Use:   "send-dm-group",
		Short: "Send one deliberate multi-user DM",
		Args:  cobra.NoArgs,
		Example: "pumble message send-dm-group --email ann@example.com --email ben@example.com " +
			"--text 'team sync in 10'",
		RunE: func(_ *cobra.Command, _ []string) error {
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			actor, err := deriveDirectMessageGroupActor(commandContext.Context, client, emails, userIDs)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			service := messaging.DirectMessageGroupService{Repository: client}
			result, err := service.Send(commandContext.Context, messaging.DirectMessageGroupRequest{
				Emails:  emails,
				UserIDs: userIDs,
				Text:    text,
				Preview: commandContext.Options.Preview,
				Actor:   actor,
			})
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, "message send-dm-group", sendMode(commandContext), string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringArrayVar(&emails, "email", nil, "Canonical recipient email (repeat for multiple recipients)")
	command.Flags().StringArrayVar(&userIDs, "user-id", nil, "Canonical recipient user ID (repeat for multiple recipients)")
	command.Flags().StringVar(&text, "text", "", "Message body")
	_ = command.MarkFlagRequired("text")
	return command
}

func newMessageSendChannelCommand(commandContext *CommandContext) *cobra.Command {
	var channelName string
	var channelID string
	var target string
	var text string

	command := &cobra.Command{
		Use:     "send-channel",
		Short:   "Send one channel message",
		Args:    cobra.NoArgs,
		Example: "pumble message send-channel --target bot --text 'deploy complete' --preview",
		RunE: func(_ *cobra.Command, _ []string) error {
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			aliasResolver, err := newAliasCommandService(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			service := messaging.SendChannelService{
				Repository: client,
				Targets:    aliasResolver,
			}
			result, err := service.Send(commandContext.Context, messaging.SendChannelRequest{
				Target: target,
				Channel: messaging.ChannelSelector{
					ChannelID:   channelID,
					ChannelName: channelName,
				},
				Text:    text,
				Preview: commandContext.Options.Preview,
			})
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, "message send-channel", sendMode(commandContext), string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().StringVar(&target, "target", "", "Canonical or alias-backed channel target")
	command.Flags().StringVar(&text, "text", "", "Message body")
	_ = command.MarkFlagRequired("text")
	return command
}

func newMessageHistoryCommand(commandContext *CommandContext) *cobra.Command {
	var channelName string
	var channelID string
	var limit int

	command := &cobra.Command{
		Use:     "history",
		Short:   "Inspect recent visible messages in one channel",
		Args:    cobra.NoArgs,
		Example: "pumble message history --channel-name bot --limit 20",
		RunE: func(_ *cobra.Command, _ []string) error {
			selector := messaging.ChannelSelector{
				ChannelID:   channelID,
				ChannelName: channelName,
			}
			if err := selector.Validate(); err != nil {
				return err
			}
			if limit <= 0 {
				return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "history limit must be greater than zero")
			}

			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return err
			}

			service := messaging.HistoryService{
				Repository: client,
				Users:      client,
			}
			result, err := service.History(commandContext.Context, messaging.HistoryRequest{
				Channel: selector,
				Limit:   limit,
			})
			if err != nil {
				return err
			}

			return renderCommandResult(commandContext, "message history", output.ModeInspect, string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().IntVar(&limit, "limit", 20, "Maximum number of recent visible messages")
	return command
}

func newMessageSearchCommand(commandContext *CommandContext) *cobra.Command {
	var channelName string
	var channelID string
	var query string

	command := &cobra.Command{
		Use:     "search",
		Short:   "Search visible messages within one channel",
		Args:    cobra.NoArgs,
		Example: "pumble message search --channel-name bot --query deploy",
		RunE: func(_ *cobra.Command, _ []string) error {
			selector := messaging.ChannelSelector{
				ChannelID:   channelID,
				ChannelName: channelName,
			}
			if err := selector.Validate(); err != nil {
				return err
			}
			trimmedQuery := strings.TrimSpace(query)
			if trimmedQuery == "" {
				return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "search query is required")
			}

			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return err
			}

			service := messaging.SearchService{
				Repository: client,
				Users:      client,
			}
			result, err := service.Search(commandContext.Context, messaging.SearchRequest{
				Channel: selector,
				Query:   trimmedQuery,
			})
			if err != nil {
				return err
			}

			return renderCommandResult(commandContext, "message search", output.ModeInspect, string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().StringVar(&query, "query", "", "Case-insensitive message text query")
	_ = command.MarkFlagRequired("query")
	return command
}

func newMessageReplyCommand(commandContext *CommandContext) *cobra.Command {
	var messageID string
	var channelName string
	var channelID string
	var text string

	command := &cobra.Command{
		Use:     "reply",
		Short:   "Reply to one message",
		Args:    cobra.NoArgs,
		Example: "pumble message reply --channel-name bot --message-id m_root --text 'deploy complete'",
		RunE: func(_ *cobra.Command, _ []string) error {
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			service := messaging.ReplyService{Repository: client}
			result, err := service.Reply(commandContext.Context, messaging.ReplyRequest{
				Channel: messaging.ChannelSelector{
					ChannelID:   channelID,
					ChannelName: channelName,
				},
				MessageID: messageID,
				Text:      text,
				Preview:   commandContext.Options.Preview,
			})
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, "message reply", sendMode(commandContext), string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&messageID, "message-id", "", "Exact visible message ID")
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().StringVar(&text, "text", "", "Reply body")
	_ = command.MarkFlagRequired("message-id")
	_ = command.MarkFlagRequired("text")
	return command
}

func newMessageEditCommand(commandContext *CommandContext) *cobra.Command {
	var messageID string
	var channelName string
	var channelID string
	var text string

	command := &cobra.Command{
		Use:     "edit",
		Short:   "Edit one message",
		Args:    cobra.NoArgs,
		Example: "pumble message edit --channel-name bot --message-id m_123 --text 'replacement'",
		RunE: func(_ *cobra.Command, _ []string) error {
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			service := messaging.EditService{Repository: client}
			result, err := service.Edit(commandContext.Context, messaging.EditRequest{
				Channel: messaging.ChannelSelector{
					ChannelID:   channelID,
					ChannelName: channelName,
				},
				MessageID: messageID,
				Text:      text,
				Preview:   commandContext.Options.Preview,
			})
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, "message edit", sendMode(commandContext), string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&messageID, "message-id", "", "Exact visible message ID")
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().StringVar(&text, "text", "", "Replacement message body")
	_ = command.MarkFlagRequired("message-id")
	_ = command.MarkFlagRequired("text")
	return command
}

func newMessageDeleteCommand(commandContext *CommandContext) *cobra.Command {
	var messageID string
	var channelName string
	var channelID string

	command := &cobra.Command{
		Use:     "delete",
		Short:   "Delete one message",
		Args:    cobra.NoArgs,
		Example: "pumble message delete --channel-name bot --message-id m_123 --preview",
		RunE: func(_ *cobra.Command, _ []string) error {
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			service := messaging.DeleteService{Repository: client}
			result, err := service.Delete(commandContext.Context, messaging.DeleteRequest{
				Channel: messaging.ChannelSelector{
					ChannelID:   channelID,
					ChannelName: channelName,
				},
				MessageID: messageID,
				Preview:   commandContext.Options.Preview,
			})
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, "message delete", sendMode(commandContext), string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&messageID, "message-id", "", "Exact visible message ID")
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	_ = command.MarkFlagRequired("message-id")
	return command
}

func newAliasCommandService(commandContext *CommandContext) (*alias.CommandService, error) {
	store, err := newConfigStore(commandContext.Options.ConfigDir)
	if err != nil {
		return nil, err
	}

	return &alias.CommandService{
		Store:   configstore.NewAliasCatalogStore(store),
		Service: alias.Service{},
	}, nil
}

func sendMode(commandContext *CommandContext) output.Mode {
	if commandContext.Options.Preview {
		return output.ModePreview
	}
	return output.ModeLive
}

func deriveDirectMessageGroupActor(ctx context.Context, client *addonapi.Client, emails []string, userIDs []string) (targeting.ParticipantRef, error) {
	conversations, err := client.ListConversations(ctx)
	if err != nil {
		return targeting.ParticipantRef{}, err
	}

	candidateIDs := currentUserCandidateIDs(conversations)
	if len(candidateIDs) == 0 {
		return targeting.ParticipantRef{}, nil
	}

	users, err := client.ListUsers(ctx)
	if err != nil {
		return targeting.ParticipantRef{}, err
	}

	usersByID := make(map[string]discovery.User, len(users))
	candidateEmails := make([]string, 0, len(candidateIDs))
	for _, user := range users {
		usersByID[strings.TrimSpace(user.ID)] = user
	}
	for _, candidateID := range candidateIDs {
		if email := strings.ToLower(strings.TrimSpace(usersByID[candidateID].Email)); email != "" {
			candidateEmails = append(candidateEmails, email)
		}
	}

	if len(candidateIDs) == 1 {
		user := usersByID[candidateIDs[0]]
		return targeting.ParticipantRef{
			UserID:      candidateIDs[0],
			Email:       strings.TrimSpace(user.Email),
			DisplayName: strings.TrimSpace(user.Name),
		}, nil
	}

	if requestOverlapsCurrentUserCandidates(emails, userIDs, candidateIDs, candidateEmails) {
		return targeting.ParticipantRef{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "could not derive caller identity safely for direct-message-group validation"),
			map[string]any{
				"candidateUserIds": candidateIDs,
				"candidateEmails":  candidateEmails,
			},
		)
	}

	return targeting.ParticipantRef{}, nil
}

func currentUserCandidateIDs(conversations []discovery.Conversation) []string {
	var intersection []string
	for _, conversation := range conversations {
		if conversation.Kind != discovery.ConversationKindDM && conversation.Kind != discovery.ConversationKindDMGroup {
			continue
		}
		if len(conversation.ParticipantIDs) == 0 {
			continue
		}

		current := make([]string, 0, len(conversation.ParticipantIDs))
		for _, participantID := range conversation.ParticipantIDs {
			participantID = strings.TrimSpace(participantID)
			if participantID != "" {
				current = append(current, participantID)
			}
		}
		if len(current) == 0 {
			continue
		}

		if intersection == nil {
			intersection = current
			continue
		}

		intersection = intersectStrings(intersection, current)
		if len(intersection) == 0 {
			return nil
		}
	}

	slices.Sort(intersection)
	return intersection
}

func intersectStrings(left, right []string) []string {
	rightSet := make(map[string]struct{}, len(right))
	for _, value := range right {
		rightSet[value] = struct{}{}
	}

	intersection := make([]string, 0, len(left))
	for _, value := range left {
		if _, ok := rightSet[value]; ok {
			intersection = append(intersection, value)
		}
	}
	return intersection
}

func requestOverlapsCurrentUserCandidates(emails, userIDs, candidateIDs, candidateEmails []string) bool {
	candidateUserIDSet := make(map[string]struct{}, len(candidateIDs))
	for _, value := range candidateIDs {
		candidateUserIDSet[strings.TrimSpace(value)] = struct{}{}
	}
	for _, value := range userIDs {
		if _, ok := candidateUserIDSet[strings.TrimSpace(value)]; ok {
			return true
		}
	}

	candidateEmailSet := make(map[string]struct{}, len(candidateEmails))
	for _, value := range candidateEmails {
		candidateEmailSet[strings.ToLower(strings.TrimSpace(value))] = struct{}{}
	}
	for _, value := range emails {
		if _, ok := candidateEmailSet[strings.ToLower(strings.TrimSpace(value))]; ok {
			return true
		}
	}

	return false
}
