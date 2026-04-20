package cli

import (
	"strings"

	"github.com/spf13/cobra"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/threads"
)

func newThreadCommand(commandContext *CommandContext) *cobra.Command {
	return newNamespaceCommand("thread", "Inspect one message thread", commandContext,
		newThreadGetCommand(commandContext),
	)
}

func newThreadGetCommand(commandContext *CommandContext) *cobra.Command {
	var messageID string
	var channelID string
	var channelName string
	var limit int

	command := &cobra.Command{
		Use:     "get (--channel-id <id> | --channel-name <name>) --message-id <id> [--limit <n>]",
		Short:   "Get one thread",
		Args:    cobra.NoArgs,
		Example: "pumble thread get --channel-name bot --message-id m_root",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := (messaging.ChannelSelector{ChannelID: channelID, ChannelName: channelName}).Validate(); err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			if strings.TrimSpace(messageID) == "" {
				return commandFailure(coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "thread root message ID is required"), output.ModeInspect, nil)
			}
			if cmd.Flags().Changed("limit") && limit <= 0 {
				return commandFailure(coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "thread reply limit must be greater than zero"), output.ModeInspect, nil)
			}
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return err
			}

			service := threads.Service{
				Repository: client,
				Users:      client,
			}
			result, err := service.Get(commandContext.Context, threads.GetRequest{
				Channel: messaging.ChannelSelector{
					ChannelID:   channelID,
					ChannelName: channelName,
				},
				MessageID:     messageID,
				Limit:         limit,
				LimitProvided: cmd.Flags().Changed("limit"),
			})
			if err != nil {
				return commandFailure(err, output.ModeInspect, output.CredentialSourceValue(string(credentials.Source.Kind)))
			}
			return renderCommandResult(commandContext, "thread get", output.ModeInspect, string(credentials.Source.Kind), result)
		},
	}
	command.Flags().StringVar(&messageID, "message-id", "", "Exact visible thread root message ID")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().IntVar(&limit, "limit", 0, "Optional maximum number of visible replies")
	_ = command.MarkFlagRequired("message-id")
	return command
}
