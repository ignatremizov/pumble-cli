package cli

import (
	"github.com/spf13/cobra"

	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/alias"
	"github.com/ignat/pumble-cli/internal/core/output"
)

const (
	aliasAddUse    = "add --alias <value> --kind <user|channel> ((--user-id <id> | --email <email>) | (--channel-id <id> | --channel-name <name>)) [--display-name <text>]"
	aliasUpdateUse = "update --alias <value> [--new-alias <value>] [--kind <user|channel>] [((--user-id <id> | --email <email>) | (--channel-id <id> | --channel-name <name>))] [--display-name <text>]"
)

func newAliasCommand(commandContext *CommandContext) *cobra.Command {
	command := &cobra.Command{
		Use:   "alias",
		Short: "Manage local aliases",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if commandContext.Options.JSON {
				return writePlaceholderEnvelope(commandContext.Streams.Out, "alias", output.ModeInspect, cmd.Commands())
			}
			return cmd.Help()
		},
	}

	command.AddCommand(
		newAliasAddCommand(commandContext),
		newAliasUpdateCommand(commandContext),
		newAliasListCommand(commandContext),
		newAliasRemoveCommand(commandContext),
	)

	return command
}

func newAliasAddCommand(commandContext *CommandContext) *cobra.Command {
	var input alias.AddInput

	command := &cobra.Command{
		Use:   aliasAddUse,
		Short: "Add a local alias",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			service, err := newAliasService(commandContext)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			result, err := service.Add(commandContext.Context, input)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			return writeCommandSuccess(commandContext.Streams, commandContext.Options.JSON, "alias add", output.ModeInspect, nil, result)
		},
	}

	bindAliasMutationFlags(command, &input.Alias, &input.Kind, &input.UserID, &input.Email, &input.ChannelID, &input.ChannelName, &input.DisplayName)
	return command
}

func newAliasUpdateCommand(commandContext *CommandContext) *cobra.Command {
	var input alias.UpdateInput

	command := &cobra.Command{
		Use:   aliasUpdateUse,
		Short: "Update a local alias",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			service, err := newAliasService(commandContext)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			result, err := service.Update(commandContext.Context, input)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			return writeCommandSuccess(commandContext.Streams, commandContext.Options.JSON, "alias update", output.ModeInspect, nil, result)
		},
	}

	command.Flags().StringVar(&input.Alias, "alias", "", "Existing alias to update")
	command.Flags().StringVar(&input.NewAlias, "new-alias", "", "Optional replacement alias value")
	command.Flags().StringVar((*string)(&input.Kind), "kind", "", "Alias kind: user or channel")
	command.Flags().StringVar(&input.UserID, "user-id", "", "Canonical user ID")
	command.Flags().StringVar(&input.Email, "email", "", "Canonical user email")
	command.Flags().StringVar(&input.ChannelID, "channel-id", "", "Canonical channel ID")
	command.Flags().StringVar(&input.ChannelName, "channel-name", "", "Canonical channel name")
	command.Flags().StringVar(&input.DisplayName, "display-name", "", "Display name used for list output and shorthand derivation")

	return command
}

func newAliasListCommand(commandContext *CommandContext) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List local aliases",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			service, err := newAliasService(commandContext)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			result, err := service.List(commandContext.Context)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			return writeCommandSuccess(commandContext.Streams, commandContext.Options.JSON, "alias list", output.ModeInspect, nil, result)
		},
	}
}

func newAliasRemoveCommand(commandContext *CommandContext) *cobra.Command {
	var input alias.RemoveInput

	command := &cobra.Command{
		Use:   "remove --alias <value>",
		Short: "Remove a local alias",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			service, err := newAliasService(commandContext)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			result, err := service.Remove(commandContext.Context, input)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
			return writeCommandSuccess(commandContext.Streams, commandContext.Options.JSON, "alias remove", output.ModeInspect, nil, result)
		},
	}

	command.Flags().StringVar(&input.Alias, "alias", "", "Alias to remove")
	return command
}

func newAliasService(commandContext *CommandContext) (alias.CommandService, error) {
	store, err := newConfigStore(commandContext.Options.ConfigDir)
	if err != nil {
		return alias.CommandService{}, err
	}
	return alias.CommandService{
		Store:   configstore.NewAliasCatalogStore(store),
		Service: alias.Service{},
	}, nil
}

func bindAliasMutationFlags(command *cobra.Command, aliasValue *string, kind *alias.Kind, userID, email, channelID, channelName, displayName *string) {
	command.Flags().StringVar(aliasValue, "alias", "", "Alias value")
	command.Flags().StringVar((*string)(kind), "kind", "", "Alias kind: user or channel")
	command.Flags().StringVar(userID, "user-id", "", "Canonical user ID")
	command.Flags().StringVar(email, "email", "", "Canonical user email")
	command.Flags().StringVar(channelID, "channel-id", "", "Canonical channel ID")
	command.Flags().StringVar(channelName, "channel-name", "", "Canonical channel name")
	command.Flags().StringVar(displayName, "display-name", "", "Display name used for list output and shorthand derivation")
}
