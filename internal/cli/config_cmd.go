package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/adapters/sessionstore"
	"github.com/ignat/pumble-cli/internal/core/auth"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/platform/paths"
)

var (
	newConfigInitDesktopSessionStore = func() files.SessionStore { return sessionstore.DesktopResolver{} }
	newConfigInitBrowserSessionStore = func() files.MultiSessionStore { return sessionstore.BrowserResolver{} }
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
		Use:   "init [--saved-api-key <key>] [--workspace-label <label>] [--api-base-url <url>]",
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
				if !commandContext.Options.JSON {
					_, _ = fmt.Fprint(commandContext.Streams.ErrOut, "Saved API key: ")
				}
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
			result.FileTransferSession = detectConfigInitFileTransferSession(commandContext)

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

func detectConfigInitFileTransferSession(commandContext *CommandContext) auth.FileTransferSessionStatus {
	status := auth.FileTransferSessionStatus{}
	warnings := make([]string, 0, 4)

	if commandContext == nil {
		return status
	}

	if desktopStore := newConfigInitDesktopSessionStore(); desktopStore != nil {
		source, err := desktopStore.Resolve(commandContext.Context)
		if err != nil {
			warnings = append(warnings, summarizeConfigInitSessionWarning("desktop app", err))
		} else {
			download, upload := classifyConfigInitSessionSource(source)
			if download {
				status.DownloadSources = appendUniqueConfigInitSessionSource(status.DownloadSources, source)
			}
			if upload {
				status.UploadSources = appendUniqueConfigInitSessionSource(status.UploadSources, source)
			}
		}
	}

	if browserStore := newConfigInitBrowserSessionStore(); browserStore != nil {
		sources, err := browserStore.ResolveAll(commandContext.Context)
		if err != nil {
			warnings = append(warnings, summarizeConfigInitSessionWarning("browser", err))
		} else {
			for _, source := range sources {
				download, upload := classifyConfigInitSessionSource(source)
				if download {
					status.DownloadSources = appendUniqueConfigInitSessionSource(status.DownloadSources, source)
				}
				if upload {
					status.UploadSources = appendUniqueConfigInitSessionSource(status.UploadSources, source)
				}
			}
		}
	}

	status.DownloadReady = len(status.DownloadSources) > 0
	status.UploadReady = len(status.UploadSources) > 0

	switch {
	case !status.DownloadReady && !status.UploadReady:
		warnings = append(warnings, "file download and upload will not work until you log into the Pumble desktop app or a supported browser session")
	case !status.DownloadReady:
		warnings = append(warnings, "file download will not work until a compatible local Pumble session is available")
	case !status.UploadReady:
		warnings = append(warnings, "file upload will not work until a compatible local Pumble session is available")
	}

	status.Warnings = uniqueStrings(warnings)
	return status
}

func summarizeConfigInitSessionWarning(label string, err error) string {
	label = strings.TrimSpace(label)
	if label == "" {
		label = "session"
	}
	if err == nil {
		return label + " session not available"
	}
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.Contains(message, "did not contain auth token or cookies"):
		return label + " session not available"
	case strings.Contains(message, "no such file or directory"):
		return label + " session not available"
	default:
		return label + " session not available: " + strings.TrimSpace(err.Error())
	}
}

func classifyConfigInitSessionSource(source files.SessionSource) (download bool, upload bool) {
	download = source.HasDownloadAuthForURL("https://files.pumble.com/probe")
	upload = strings.TrimSpace(source.AuthToken) != "" &&
		strings.TrimSpace(source.WorkspaceID) != "" &&
		strings.TrimSpace(source.WorkspaceUserID) != ""
	return download, upload
}

func appendUniqueConfigInitSessionSource(existing []auth.FileTransferSessionSource, source files.SessionSource) []auth.FileTransferSessionSource {
	candidate := auth.FileTransferSessionSource{
		Kind:      strings.TrimSpace(source.Kind),
		StoreType: strings.TrimSpace(source.StoreType),
	}
	for _, item := range existing {
		if item.Kind == candidate.Kind && item.StoreType == candidate.StoreType {
			return existing
		}
	}
	return append(existing, candidate)
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
