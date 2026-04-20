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
			if err := validateSendDMCommandInput(email, userID, target, text); err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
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
			previewResult, err := (messaging.DirectMessageGroupService{}).Send(commandContext.Context, messaging.DirectMessageGroupRequest{
				Emails:  emails,
				UserIDs: userIDs,
				Text:    text,
				Preview: true,
			})
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
			if commandContext.Options.Preview {
				return renderCommandResult(commandContext, "message send-dm-group", sendMode(commandContext), "", previewResult)
			}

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
			if err := validateSendChannelCommandInput(channelID, channelName, target, text); err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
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
		Use:     "reply",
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
		Use:     "edit",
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
		Use:     "delete",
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
		return targeting.ParticipantRef{}, err
	}

	usersByID := make(map[string]discovery.User, len(users))
	for _, user := range users {
		usersByID[strings.TrimSpace(user.ID)] = user
	}

	recipientEmails := normalizeRecipientEmails(emails)
	recipientUserIDs := normalizeRecipientIDs(userIDs)
	candidateIDs := actorCandidatesForRecipients(conversations, recipientEmails, recipientUserIDs)
	if len(candidateIDs) == 1 {
		if user, ok := usersByID[candidateIDs[0]]; ok {
			return participantRefForUser(user), nil
		}
		return targeting.ParticipantRef{UserID: candidateIDs[0]}, nil
	}
	currentUserIDs := currentUserCandidateIDs(conversations)
	if len(currentUserIDs) == 1 && requestedRecipientsContainUser(currentUserIDs[0], recipientEmails, recipientUserIDs, usersByID) {
		if user, ok := usersByID[currentUserIDs[0]]; ok {
			return participantRefForUser(user), nil
		}
		return targeting.ParticipantRef{UserID: currentUserIDs[0]}, nil
	}

	return targeting.ParticipantRef{}, nil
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
	candidates := make(map[string]struct{})
	for _, conversation := range conversations {
		if conversation.Kind != discovery.ConversationKindDM || len(conversation.Participants) != 2 {
			continue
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
			continue
		}

		otherIndex := 1 - matchIndex
		candidateID := strings.TrimSpace(conversation.Participants[otherIndex].UserID)
		if candidateID == "" && otherIndex < len(conversation.ParticipantIDs) {
			candidateID = strings.TrimSpace(conversation.ParticipantIDs[otherIndex])
		}
		if candidateID != "" {
			candidates[candidateID] = struct{}{}
		}
	}
	return sortedKeys(candidates)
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

func requestedRecipientsContainUser(
	userID string,
	recipientEmails map[string]struct{},
	recipientUserIDs map[string]struct{},
	usersByID map[string]discovery.User,
) bool {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false
	}
	if _, ok := recipientUserIDs[userID]; ok {
		return true
	}
	user := usersByID[userID]
	email := strings.ToLower(strings.TrimSpace(user.Email))
	if email == "" {
		return false
	}
	_, ok := recipientEmails[email]
	return ok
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
