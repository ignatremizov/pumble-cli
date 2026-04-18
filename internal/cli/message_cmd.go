package cli

import (
	"strings"

	"github.com/spf13/cobra"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/output"
)

func newMessageCommand(commandContext *CommandContext) *cobra.Command {
	return newNamespaceCommand("message", "Inspect and mutate messages", commandContext,
		newPlaceholderCommand("send-dm", "Send one direct message", "message send-dm", commandContext),
		newPlaceholderCommand("send-dm-group", "Send one deliberate multi-user DM", "message send-dm-group", commandContext),
		newPlaceholderCommand("send-channel", "Send one channel message", "message send-channel", commandContext),
		newMessageHistoryCommand(commandContext),
		newMessageSearchCommand(commandContext),
		newPlaceholderCommand("reply", "Reply to one message", "message reply", commandContext),
		newPlaceholderCommand("edit", "Edit one message", "message edit", commandContext),
		newPlaceholderCommand("delete", "Delete one message", "message delete", commandContext),
	)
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
