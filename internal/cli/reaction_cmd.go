package cli

import (
	"strings"

	"github.com/spf13/cobra"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/messaging"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/reactions"
)

func newReactionCommand(commandContext *CommandContext) *cobra.Command {
	return newNamespaceCommand("reaction", "Add or remove reactions", commandContext,
		newReactionAddCommand(commandContext),
		newReactionRemoveCommand(commandContext),
	)
}

func newReactionAddCommand(commandContext *CommandContext) *cobra.Command {
	return newReactionMutationCommand(commandContext, reactions.ActionAdd)
}

func newReactionRemoveCommand(commandContext *CommandContext) *cobra.Command {
	return newReactionMutationCommand(commandContext, reactions.ActionRemove)
}

func newReactionMutationCommand(commandContext *CommandContext, action reactions.Action) *cobra.Command {
	var messageID string
	var channelID string
	var channelName string
	var emoji string

	use := "add"
	short := "Add one reaction"
	commandID := "reaction add"
	example := "pumble reaction add --channel-name bot --message-id m_123 --emoji :white_check_mark:"
	if action == reactions.ActionRemove {
		use = "remove"
		short = "Remove one reaction"
		commandID = "reaction remove"
		example = "pumble reaction remove --channel-name bot --message-id m_123 --emoji :white_check_mark:"
	}

	command := &cobra.Command{
		Use:     use + " (--channel-id <id> | --channel-name <name>) --message-id <id> --emoji <emoji>",
		Short:   short,
		Args:    cobra.NoArgs,
		Example: example,
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := validateReactionCommandInput(messageID, channelID, channelName, emoji); err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, sendMode(commandContext), nil)
			}

			service := reactions.Service{Repository: client}
			request := reactions.MutationRequest{
				MessageID:   messageID,
				ChannelID:   channelID,
				ChannelName: channelName,
				Emoji:       emoji,
				Preview:     commandContext.Options.Preview,
			}

			var result reactions.MutationResult
			if action == reactions.ActionAdd {
				result, err = service.Add(commandContext.Context, request)
			} else {
				result, err = service.Remove(commandContext.Context, request)
			}
			if err != nil {
				return commandFailure(err, sendMode(commandContext), output.CredentialSourceValue(string(credentials.Source.Kind)))
			}

			return renderCommandResult(commandContext, commandID, sendMode(commandContext), string(credentials.Source.Kind), result)
		},
	}

	command.Flags().StringVar(&messageID, "message-id", "", "Exact visible message ID")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&emoji, "emoji", "", "Reaction emoji value")
	_ = command.MarkFlagRequired("message-id")
	_ = command.MarkFlagRequired("emoji")
	return command
}

func validateReactionCommandInput(messageID, channelID, channelName, emoji string) error {
	if err := (messaging.ChannelSelector{ChannelID: channelID, ChannelName: channelName}).Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(messageID) == "" {
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "reaction requires an explicit channel message reference"),
			map[string]any{"messageId": "", "channelId": strings.TrimSpace(channelID), "channel": strings.TrimSpace(channelName)},
		)
	}
	if strings.TrimSpace(emoji) == "" {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "reaction emoji is required")
	}
	return nil
}
