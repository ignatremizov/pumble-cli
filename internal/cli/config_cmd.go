package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/auth"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/platform/paths"
)

func newConfigCommand(commandContext *CommandContext) *cobra.Command {
	command := &cobra.Command{
		Use:   "config",
		Short: "Manage local configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if commandContext.Options.JSON {
				return writePlaceholderEnvelope(commandContext.Streams.Out, "config", output.ModeInspect, cmd.Commands())
			}
			return cmd.Help()
		},
	}

	command.AddCommand(
		newConfigInitCommand(commandContext),
		newConfigShowCommand(commandContext),
		newConfigValidateCommand(commandContext),
	)

	return command
}

func newConfigInitCommand(commandContext *CommandContext) *cobra.Command {
	var workspaceLabel string
	var savedAPIKey string
	var apiBaseURL string

	command := &cobra.Command{
		Use:   "init",
		Short: "Initialize local configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := newConfigStore(commandContext.Options.ConfigDir)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}

			if cmd.Flags().Changed("saved-api-key") && savedAPIKey == "" {
				return commandFailure(auth.ErrInvalidProfile("saved API key is required"), output.ModeInspect, nil)
			}

			if !cmd.Flags().Changed("saved-api-key") {
				if commandContext.Options.JSON {
					return commandFailure(auth.ErrInvalidProfile("config init --json requires --saved-api-key to avoid interactive secret input"), output.ModeInspect, nil)
				}
				_, _ = fmt.Fprint(commandContext.Streams.ErrOut, "Saved API key: ")
				savedAPIKey, err = auth.ReadAPIKeyInput(commandContext.Streams.In)
				if err != nil {
					return commandFailure(err, output.ModeInspect, nil)
				}
			}

			result, err := auth.ConfigInitCommand{Store: store}.Execute(commandContext.Context, auth.ConfigInitInput{
				APIKey:         savedAPIKey,
				WorkspaceLabel: workspaceLabel,
				APIBaseURL:     apiBaseURL,
			})
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}

			return writeCommandSuccess(commandContext.Streams, commandContext.Options.JSON, "config init", output.ModeInspect, nil, result)
		},
	}

	command.Flags().StringVar(&workspaceLabel, "workspace-label", "", "Optional saved workspace label")
	command.Flags().StringVar(&savedAPIKey, "saved-api-key", "", "Saved API key to persist without prompting")
	command.Flags().StringVar(&apiBaseURL, "api-base-url", "", "Override the addon API base URL for the saved profile")

	return command
}

func newConfigShowCommand(commandContext *CommandContext) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show local configuration",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			store, err := newConfigStore(commandContext.Options.ConfigDir)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}

			result, err := auth.ConfigShowCommand{
				Store: store,
				Selector: auth.Selector{
					EnvAPIKey:    commandContext.Options.APIKey,
					EnvAPIKeySet: commandContext.Options.APIKeyProvided,
					Saved:        configstore.NewCredentialStore(store),
				},
			}.Execute(commandContext.Context)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}

			credentialSource := output.CredentialSourceValue(result.CredentialSource)
			if result.CredentialSource == "" {
				credentialSource = nil
			}

			return writeCommandSuccess(commandContext.Streams, commandContext.Options.JSON, "config show", output.ModeInspect, credentialSource, result)
		},
	}
}

func newConfigValidateCommand(commandContext *CommandContext) *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Validate active credentials",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			store, err := newConfigStore(commandContext.Options.ConfigDir)
			if err != nil {
				return commandFailure(err, output.ModeValidate, nil)
			}

			result, source, err := auth.ConfigValidateCommand{
				Store: store,
				Selector: auth.Selector{
					EnvAPIKey:    commandContext.Options.APIKey,
					EnvAPIKeySet: commandContext.Options.APIKeyProvided,
					Saved:        configstore.NewCredentialStore(store),
				},
				Validator: addonapi.Validator{},
			}.Execute(commandContext.Context)
			if err != nil {
				credentialSource := output.CredentialSourceValue(string(source))
				if source == "" {
					credentialSource = nil
				}
				return commandFailure(err, output.ModeValidate, credentialSource)
			}

			return writeCommandSuccess(
				commandContext.Streams,
				commandContext.Options.JSON,
				"config validate",
				output.ModeValidate,
				output.CredentialSourceValue(string(source)),
				result,
			)
		},
	}
}

func newConfigStore(override string) (*configstore.Store, error) {
	configDir, err := paths.ConfigDir(override)
	if err != nil {
		return nil, err
	}
	return configstore.NewStore(configDir, nil), nil
}
