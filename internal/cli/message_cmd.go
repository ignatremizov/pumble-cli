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
		Use:     "send-dm (--email <email> | --user-id <id> | --target <target>) --text <text>",
		Short:   "Send one direct message",
		Args:    cobra.NoArgs,
		Example: "pumble message send-dm --target ann --text 'hi @AnnMorrison'",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := validateSendDMCommandInput(email, userID, target, text); err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
			aliasResolver, err := prepareDirectMessageAliasResolver(commandContext, target)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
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
		Use:   "send-dm-group (--email <email>... | --user-id <id>...) --text <text>",
		Short: "Send one deliberate multi-user DM",
		Args:  cobra.NoArgs,
		Example: "pumble message send-dm-group --email ann@example.com --email ben@example.com " +
			"--text 'team sync in 10'",
		RunE: func(_ *cobra.Command, _ []string) error {
			_, err := (messaging.DirectMessageGroupService{}).Send(commandContext.Context, messaging.DirectMessageGroupRequest{
				Emails:  emails,
				UserIDs: userIDs,
				Text:    text,
				Preview: true,
				Actor:   targeting.ParticipantRef{UserID: "__preflight__"},
			})
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			actor, err := deriveDirectMessageGroupActor(commandContext.Context, client, emails, userIDs)
			if err != nil {
				if commandContext.Options.Preview {
					actor = targeting.ParticipantRef{}
				} else {
					return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
				}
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
		Use:     "send-channel (--channel-id <id> | --channel-name <name> | --target <target>) --text <text>",
		Short:   "Send one channel message",
		Args:    cobra.NoArgs,
		Example: "pumble message send-channel --target bot --text 'deploy complete' --preview",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := validateSendChannelCommandInput(channelID, channelName, target, text); err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
			aliasResolver, err := prepareChannelAliasResolver(commandContext, target)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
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
		Use:     "history (--channel-id <id> | --channel-name <name>) [--limit <n>]",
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
				return commandFailure(err, output.ModeInspect, output.CredentialSourceValue(string(credentials.Source.Kind)))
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
		Use:     "search (--channel-id <id> | --channel-name <name>) --query <text>",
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
				return commandFailure(err, output.ModeInspect, output.CredentialSourceValue(string(credentials.Source.Kind)))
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
		Use:     "reply (--channel-id <id> | --channel-name <name>) --message-id <id> --text <text>",
		Short:   "Reply to one message",
		Args:    cobra.NoArgs,
		Example: "pumble message reply --channel-name bot --message-id m_root --text 'deploy complete'",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := validateReplyCommandInput(channelID, channelName, messageID, text); err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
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
		Use:     "edit (--channel-id <id> | --channel-name <name>) --message-id <id> --text <text>",
		Short:   "Edit one message",
		Args:    cobra.NoArgs,
		Example: "pumble message edit --channel-name bot --message-id m_123 --text 'replacement'",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := validateEditCommandInput(channelID, channelName, messageID, text); err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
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
		Use:     "delete (--channel-id <id> | --channel-name <name>) --message-id <id>",
		Short:   "Delete one message",
		Args:    cobra.NoArgs,
		Example: "pumble message delete --channel-name bot --message-id m_123 --preview",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := validateDeleteCommandInput(channelID, channelName, messageID); err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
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

func validateReplyCommandInput(channelID, channelName, messageID, text string) error {
	if err := (messaging.ChannelSelector{ChannelID: channelID, ChannelName: channelName}).Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(messageID) == "" {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reply requires an explicit channel message reference"),
			map[string]any{"messageId": "", "channelId": strings.TrimSpace(channelID), "channel": strings.TrimSpace(channelName)},
		)
	}
	_, err := messaging.PrepareAuthoredText(text, "reply text is required")
	return err
}

func validateSendDMCommandInput(email, userID, target, text string) error {
	if err := (messaging.DirectMessageSelector{
		Email:  email,
		UserID: userID,
		Target: target,
	}).Validate(); err != nil {
		return err
	}
	_, err := messaging.PrepareAuthoredText(text, "message text is required")
	return err
}

func validateSendChannelCommandInput(channelID, channelName, target, text string) error {
	target = strings.TrimSpace(target)
	selector := messaging.ChannelSelector{ChannelID: channelID, ChannelName: channelName}
	hasTarget := target != ""
	hasSelector := selector.CanonicalValue() != ""
	switch {
	case hasTarget && hasSelector:
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide exactly one of --target, --channel-id, or --channel-name")
	case !hasTarget && !hasSelector:
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one channel selector is required"),
			map[string]any{"selectors": []string{"target", "channelId", "channelName"}},
		)
	case hasSelector:
		if err := selector.Validate(); err != nil {
			return err
		}
	}
	_, err := messaging.PrepareAuthoredText(text, "channel message text is required")
	return err
}

func validateEditCommandInput(channelID, channelName, messageID, text string) error {
	if err := (messaging.ChannelSelector{ChannelID: channelID, ChannelName: channelName}).Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(messageID) == "" {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "edit requires an explicit channel message reference"),
			map[string]any{"messageId": "", "channelId": strings.TrimSpace(channelID), "channel": strings.TrimSpace(channelName)},
		)
	}
	_, err := messaging.PrepareAuthoredText(text, "replacement message text is required")
	return err
}

func validateDeleteCommandInput(channelID, channelName, messageID string) error {
	if err := (messaging.ChannelSelector{ChannelID: channelID, ChannelName: channelName}).Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(messageID) == "" {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "delete requires an explicit channel message reference"),
			map[string]any{"messageId": "", "channelId": strings.TrimSpace(channelID), "channel": strings.TrimSpace(channelName)},
		)
	}
	return nil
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

func prepareDirectMessageAliasResolver(commandContext *CommandContext, target string) (*alias.CommandService, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, nil
	}
	if parsed := (targeting.Parser{}).ParseTarget(target); parsed.Status == targeting.StatusResolved {
		if parsed.Selected.Kind != targeting.TargetUser {
			return nil, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target must resolve to a user"),
				map[string]any{"input": target, "kind": string(parsed.Selected.Kind)},
			)
		}
		return nil, nil
	}

	aliasResolver, aliasErr := newAliasCommandService(commandContext)
	if aliasErr != nil {
		return nil, aliasErr
	}
	resolution, resolveErr := aliasResolver.ResolveTargetInput(commandContext.Context, target)
	if resolveErr != nil {
		return nil, resolveErr
	}
	switch resolution.Status {
	case targeting.StatusResolved:
		if resolution.Selected.Kind != targeting.TargetUser {
			return nil, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target must resolve to a user"),
				map[string]any{"input": target, "kind": string(resolution.Selected.Kind)},
			)
		}
	case targeting.StatusAmbiguous:
		return nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "direct-message target matched multiple aliases"),
			map[string]any{"input": target, "matches": resolution.Matches},
		)
	case targeting.StatusInvalid:
		return nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
			map[string]any{"input": target},
		)
	}
	return aliasResolver, nil
}

func prepareChannelAliasResolver(commandContext *CommandContext, target string) (*alias.CommandService, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, nil
	}
	if parsed := (targeting.Parser{}).ParseTarget(target); parsed.Status == targeting.StatusResolved {
		if parsed.Selected.Kind != targeting.TargetChannel {
			return nil, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target must resolve to a channel"),
				map[string]any{"input": target, "kind": string(parsed.Selected.Kind)},
			)
		}
		return nil, nil
	}

	aliasResolver, aliasErr := newAliasCommandService(commandContext)
	if aliasErr != nil {
		return nil, aliasErr
	}
	resolution, resolveErr := aliasResolver.ResolveTargetInput(commandContext.Context, target)
	if resolveErr != nil {
		return nil, resolveErr
	}
	switch resolution.Status {
	case targeting.StatusResolved:
		if resolution.Selected.Kind != targeting.TargetChannel {
			return nil, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target must resolve to a channel"),
				map[string]any{"input": target, "kind": string(resolution.Selected.Kind)},
			)
		}
	case targeting.StatusAmbiguous:
		return nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "channel target matched multiple aliases"),
			map[string]any{"input": target, "matches": resolution.Matches},
		)
	case targeting.StatusInvalid:
		return nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "channel target is invalid"),
			map[string]any{"input": target},
		)
	}
	return aliasResolver, nil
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
	users, err := client.ListUsers(ctx)
	if err != nil {
		users = nil
	}

	usersByID := make(map[string]discovery.User, len(users))
	for _, user := range users {
		usersByID[strings.TrimSpace(user.ID)] = user
	}
	conversations = enrichConversationParticipants(conversations, usersByID)
	participantsByID := participantMetadataByID(conversations)

	recipientEmails := normalizeRecipientEmails(emails)
	recipientUserIDs := normalizeRecipientIDs(userIDs)
	currentUserIDs := currentUserCandidateIDs(conversations)
	if len(currentUserIDs) == 1 {
		return participantRefForUserID(currentUserIDs[0], usersByID, participantsByID), nil
	}

	candidateIDs := actorCandidatesForRecipients(conversations, recipientEmails, recipientUserIDs)
	if len(candidateIDs) == 1 {
		return participantRefForUserID(candidateIDs[0], usersByID, participantsByID), nil
	}
	if fallbackUserID, ok := inferActorFromVisibleUsers(users, recipientEmails, recipientUserIDs); ok {
		return participantRefForUserID(fallbackUserID, usersByID, participantsByID), nil
	}
	return targeting.ParticipantRef{}, nil
}

func inferActorFromVisibleUsers(users []discovery.User, recipientEmails, recipientUserIDs map[string]struct{}) (string, bool) {
	candidates := make([]string, 0, len(users))
	for _, user := range users {
		userID := strings.TrimSpace(user.ID)
		email := strings.ToLower(strings.TrimSpace(user.Email))
		if userID == "" {
			continue
		}
		if _, blocked := recipientUserIDs[userID]; blocked {
			continue
		}
		if email != "" {
			if _, blocked := recipientEmails[email]; blocked {
				continue
			}
		}
		candidates = append(candidates, userID)
	}
	if len(candidates) != 1 {
		return "", false
	}
	return candidates[0], true
}

func normalizeRecipientEmails(emails []string) map[string]struct{} {
	result := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		trimmed := strings.ToLower(strings.TrimSpace(email))
		if trimmed == "" {
			continue
		}
		result[trimmed] = struct{}{}
	}
	return result
}

func normalizeRecipientIDs(userIDs []string) map[string]struct{} {
	result := make(map[string]struct{}, len(userIDs))
	for _, userID := range userIDs {
		trimmed := strings.TrimSpace(userID)
		if trimmed == "" {
			continue
		}
		result[trimmed] = struct{}{}
	}
	return result
}

func actorCandidatesForRecipients(
	conversations []discovery.Conversation,
	recipientEmails map[string]struct{},
	recipientUserIDs map[string]struct{},
) []string {
	var intersection map[string]struct{}
	matchedConversationCount := 0
	for _, conversation := range conversations {
		candidateIDs := actorCandidateIDsForConversation(conversation, recipientEmails, recipientUserIDs)
		if len(candidateIDs) == 0 {
			continue
		}
		current := make(map[string]struct{}, len(candidateIDs))
		for _, candidateID := range candidateIDs {
			current[candidateID] = struct{}{}
		}
		if intersection == nil {
			intersection = current
		} else {
			intersection = intersectSet(intersection, current)
		}
		matchedConversationCount++
	}
	if matchedConversationCount < 1 || len(intersection) == 0 {
		return nil
	}
	return sortedKeys(intersection)
}

func actorCandidateIDsForConversation(
	conversation discovery.Conversation,
	recipientEmails map[string]struct{},
	recipientUserIDs map[string]struct{},
) []string {
	switch conversation.Kind {
	case discovery.ConversationKindDM:
		if len(conversation.Participants) != 2 {
			return nil
		}
		matchIndex := -1
		matchCount := 0
		for index, participant := range conversation.Participants {
			if participantMatchesRecipient(participant, recipientEmails, recipientUserIDs) {
				matchIndex = index
				matchCount++
			}
		}
		if matchCount != 1 {
			return nil
		}
		otherIndex := 1 - matchIndex
		candidateID := strings.TrimSpace(conversation.Participants[otherIndex].UserID)
		if candidateID == "" && otherIndex < len(conversation.ParticipantIDs) {
			candidateID = strings.TrimSpace(conversation.ParticipantIDs[otherIndex])
		}
		if candidateID == "" {
			return nil
		}
		return []string{candidateID}
	case discovery.ConversationKindDMGroup:
		unmatched := make([]string, 0, len(conversation.ParticipantIDs))
		matchCount := 0
		for index, participantID := range conversation.ParticipantIDs {
			participant := targeting.ParticipantRef{}
			if index < len(conversation.Participants) {
				participant = conversation.Participants[index]
			}
			if strings.TrimSpace(participant.UserID) == "" {
				participant.UserID = strings.TrimSpace(participantID)
			}
			if participantMatchesRecipient(participant, recipientEmails, recipientUserIDs) {
				matchCount++
				continue
			}
			if strings.TrimSpace(participant.UserID) != "" {
				unmatched = append(unmatched, strings.TrimSpace(participant.UserID))
			}
		}
		if len(unmatched) != 1 || matchCount != len(conversation.ParticipantIDs)-1 {
			return nil
		}
		return unmatched
	default:
		return nil
	}
}

func participantMatchesRecipient(
	participant targeting.ParticipantRef,
	recipientEmails map[string]struct{},
	recipientUserIDs map[string]struct{},
) bool {
	if len(recipientUserIDs) > 0 {
		_, ok := recipientUserIDs[strings.TrimSpace(participant.UserID)]
		return ok
	}
	if len(recipientEmails) > 0 {
		_, ok := recipientEmails[strings.ToLower(strings.TrimSpace(participant.Email))]
		return ok
	}
	return false
}

func sortedKeys(values map[string]struct{}) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func participantRefForUser(user discovery.User) targeting.ParticipantRef {
	return targeting.ParticipantRef{
		UserID:      strings.TrimSpace(user.ID),
		Email:       strings.TrimSpace(user.Email),
		DisplayName: strings.TrimSpace(user.Name),
	}
}

func participantMetadataByID(conversations []discovery.Conversation) map[string]targeting.ParticipantRef {
	participants := make(map[string]targeting.ParticipantRef)
	for _, conversation := range conversations {
		for _, participant := range conversation.Participants {
			userID := strings.TrimSpace(participant.UserID)
			if userID == "" {
				continue
			}
			existing := participants[userID]
			if strings.TrimSpace(existing.Email) == "" && strings.TrimSpace(participant.Email) != "" {
				existing.Email = strings.TrimSpace(participant.Email)
			}
			if strings.TrimSpace(existing.DisplayName) == "" && strings.TrimSpace(participant.DisplayName) != "" {
				existing.DisplayName = strings.TrimSpace(participant.DisplayName)
			}
			existing.UserID = userID
			participants[userID] = existing
		}
	}
	return participants
}

func enrichConversationParticipants(conversations []discovery.Conversation, usersByID map[string]discovery.User) []discovery.Conversation {
	if len(usersByID) == 0 {
		return conversations
	}
	enriched := make([]discovery.Conversation, 0, len(conversations))
	for _, conversation := range conversations {
		clone := conversation
		participants := append([]targeting.ParticipantRef(nil), conversation.Participants...)
		if len(participants) < len(conversation.ParticipantIDs) {
			extra := make([]targeting.ParticipantRef, len(conversation.ParticipantIDs)-len(participants))
			participants = append(participants, extra...)
		}
		for index, participantID := range conversation.ParticipantIDs {
			participantID = strings.TrimSpace(participantID)
			if participantID == "" {
				continue
			}
			if index >= len(participants) {
				continue
			}
			participant := participants[index]
			if strings.TrimSpace(participant.UserID) == "" {
				participant.UserID = participantID
			}
			if user, ok := usersByID[participantID]; ok {
				if strings.TrimSpace(participant.Email) == "" {
					participant.Email = strings.TrimSpace(user.Email)
				}
				if strings.TrimSpace(participant.DisplayName) == "" {
					participant.DisplayName = strings.TrimSpace(user.Name)
				}
			}
			participants[index] = participant
		}
		clone.Participants = participants
		enriched = append(enriched, clone)
	}
	return enriched
}

func participantRefForUserID(
	userID string,
	usersByID map[string]discovery.User,
	participantsByID map[string]targeting.ParticipantRef,
) targeting.ParticipantRef {
	userID = strings.TrimSpace(userID)
	if user, ok := usersByID[userID]; ok {
		return participantRefForUser(user)
	}
	if participant, ok := participantsByID[userID]; ok {
		return participant
	}
	return targeting.ParticipantRef{UserID: userID}
}

func intersectSet(left, right map[string]struct{}) map[string]struct{} {
	if len(left) == 0 || len(right) == 0 {
		return nil
	}
	intersection := make(map[string]struct{})
	for key := range left {
		if _, ok := right[key]; ok {
			intersection[key] = struct{}{}
		}
	}
	if len(intersection) == 0 {
		return nil
	}
	return intersection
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
