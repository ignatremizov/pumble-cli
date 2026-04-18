package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
)

// Execute builds and runs the CLI root command, then returns the exit code.
func Execute(ctx context.Context, args []string, streams IOStreams) int {
	jsonIntent := hasJSONIntent(args)
	root, options := NewRootCommand(ctx, streams)
	commandID := requestedCommandID(root, args)
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		classifiedErr := classifyCLIError(err)
		writeError(streams, commandID, classifiedErr, jsonIntent || options.JSON)
		return coreerrors.ExitCode(classifiedErr)
	}

	return 0
}

// NewRootCommand constructs the root command and shared command namespaces.
func NewRootCommand(ctx context.Context, streams IOStreams) (*cobra.Command, *GlobalOptions) {
	options := &GlobalOptions{}
	commandContext := &CommandContext{
		Context: ctx,
		Streams: streams,
		Options: options,
	}

	root := &cobra.Command{
		Use:           "pumble",
		Short:         "Local-first CLI for Pumble messaging workflows",
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if options.JSON {
				return writePlaceholderEnvelope(streams.Out, "pumble", output.ModeInspect, cmd.Commands())
			}
			return cmd.Help()
		},
	}

	root.SetContext(ctx)
	root.SetOut(streams.Out)
	root.SetErr(streams.ErrOut)
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpCommand(&cobra.Command{
		Use:    "__help",
		Short:  "Internal help placeholder",
		Hidden: true,
	})
	root.PersistentFlags().BoolVar(&options.JSON, "json", false, "Return structured JSON output")
	root.PersistentFlags().BoolVar(&options.Preview, "preview", false, "Resolve and validate but stop before remote mutation")
	root.PersistentFlags().StringVar(&options.ConfigDir, "config-dir", "", "Override the default XDG config directory")
	root.PersistentFlags().StringVar(&options.APIKey, "api-key", "", "Override the active API key for this invocation")

	root.AddCommand(
		newHelpCommand(root, commandContext),
		newNamespaceCommand("config", "Manage local configuration", commandContext,
			newPlaceholderCommand("init", "Initialize local configuration", "config init", commandContext),
			newPlaceholderCommand("show", "Show local configuration", "config show", commandContext),
			newPlaceholderCommand("validate", "Validate active credentials", "config validate", commandContext),
		),
		newNamespaceCommand("alias", "Manage local aliases", commandContext,
			newPlaceholderCommand("add", "Add a local alias", "alias add", commandContext),
			newPlaceholderCommand("update", "Update a local alias", "alias update", commandContext),
			newPlaceholderCommand("list", "List local aliases", "alias list", commandContext),
			newPlaceholderCommand("remove", "Remove a local alias", "alias remove", commandContext),
		),
		newNamespaceCommand("user", "Discover accessible users", commandContext,
			newPlaceholderCommand("list", "List users", "user list", commandContext),
			newPlaceholderCommand("lookup", "Look up one user", "user lookup", commandContext),
		),
		newNamespaceCommand("conversation", "Discover accessible conversations", commandContext,
			newPlaceholderCommand("list", "List conversations", "conversation list", commandContext),
			newPlaceholderCommand("lookup", "Look up one conversation", "conversation lookup", commandContext),
		),
		newNamespaceCommand("message", "Inspect and mutate messages", commandContext,
			newPlaceholderCommand("send-dm", "Send one direct message", "message send-dm", commandContext),
			newPlaceholderCommand("send-dm-group", "Send one deliberate multi-user DM", "message send-dm-group", commandContext),
			newPlaceholderCommand("send-channel", "Send one channel message", "message send-channel", commandContext),
			newPlaceholderCommand("history", "Inspect channel history", "message history", commandContext),
			newPlaceholderCommand("search", "Search one channel", "message search", commandContext),
			newPlaceholderCommand("reply", "Reply to one message", "message reply", commandContext),
			newPlaceholderCommand("edit", "Edit one message", "message edit", commandContext),
			newPlaceholderCommand("delete", "Delete one message", "message delete", commandContext),
		),
		newNamespaceCommand("thread", "Inspect one message thread", commandContext,
			newPlaceholderCommand("get", "Get one thread", "thread get", commandContext),
		),
		newNamespaceCommand("reaction", "Add or remove reactions", commandContext,
			newPlaceholderCommand("add", "Add one reaction", "reaction add", commandContext),
			newPlaceholderCommand("remove", "Remove one reaction", "reaction remove", commandContext),
		),
		newNamespaceCommand("file", "Download or upload files", commandContext,
			newPlaceholderCommand("download", "Download one file", "file download", commandContext),
			newPlaceholderCommand("upload", "Upload one file", "file upload", commandContext),
		),
	)

	return root, options
}

func newNamespaceCommand(use, short string, commandContext *CommandContext, children ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			_ = commandContext
			if commandContext.Options.JSON {
				return writePlaceholderEnvelope(commandContext.Streams.Out, use, output.ModeInspect, command.Commands())
			}
			return command.Help()
		},
	}
	cmd.AddCommand(children...)

	return cmd
}

func newPlaceholderCommand(use, short, commandID string, commandContext *CommandContext) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if commandContext.Options.JSON {
				return writePlaceholderEnvelope(commandContext.Streams.Out, commandID, output.ModeInspect, nil)
			}
			_, err := fmt.Fprintf(commandContext.Streams.Out, "%s is initialized but not yet implemented\n", commandID)
			return err
		},
	}
}

func newHelpCommand(root *cobra.Command, commandContext *CommandContext) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		Args:  cobra.ArbitraryArgs,
		RunE: func(_ *cobra.Command, args []string) error {
			targetCommand, targetCommandID, exact := inferExactCommand(root, args)
			if !exact {
				return coreerrors.WithDetails(
					coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "help topic is invalid", nil),
					map[string]any{
						"command": helpCommandID(targetCommandID),
						"topic":   strings.Join(args, " "),
					},
				)
			}
			if commandContext.Options.JSON {
				return writePlaceholderEnvelope(
					commandContext.Streams.Out,
					helpCommandID(targetCommandID),
					output.ModeInspect,
					targetCommand.Commands(),
				)
			}
			return targetCommand.Help()
		},
	}
}

func writePlaceholderEnvelope(w interface{ Write([]byte) (int, error) }, command string, mode output.Mode, subcommands []*cobra.Command) error {
	payload := map[string]any{
		"status":               "placeholder",
		"message":              fmt.Sprintf("%s command surface is initialized but not yet implemented", command),
		"availableSubcommands": visibleCommandNames(subcommands),
	}
	envelope := output.SuccessEnvelope(command, mode, nil, nil, payload)
	raw, err := output.MarshalJSONBytes(envelope)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	_, err = w.Write(raw)
	return err
}

func visibleCommandNames(subcommands []*cobra.Command) []string {
	names := make([]string, 0, len(subcommands))
	for _, command := range subcommands {
		if command.Hidden {
			continue
		}
		names = append(names, command.Name())
	}
	return names
}

func hasJSONIntent(args []string) bool {
	for _, arg := range args {
		if arg == "--json" {
			return true
		}
		if strings.HasPrefix(arg, "--json=") {
			value := strings.TrimSpace(strings.TrimPrefix(arg, "--json="))
			parsed, err := strconv.ParseBool(value)
			if err == nil {
				return parsed
			}
			return true
		}
	}
	return false
}

func requestedCommandID(root *cobra.Command, args []string) string {
	command, commandID := inferRequestedCommand(root, args)
	if command != nil && command.Name() == "help" {
		_, targetCommandID := inferRequestedCommand(root, helpTargetArgs(root, args))
		return helpCommandID(targetCommandID)
	}
	if commandID == root.Name() {
		if helpID, ok := inferFallbackHelpCommandID(root, args); ok {
			return helpID
		}
	}
	return commandID
}

func inferRequestedCommand(root *cobra.Command, args []string) (*cobra.Command, string) {
	command, commandID, _ := inferExactCommand(root, args)
	return command, commandID
}

func inferExactCommand(root *cobra.Command, args []string) (*cobra.Command, string, bool) {
	var commandPath []string
	current := root

	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			known, consumesValue := classifyFlagForCommand(current, arg)
			if !known {
				if len(commandPath) == 0 {
					if fallbackCommand, fallbackCommandID, ok := inferFallbackCommand(root, args[index+1:]); ok {
						return fallbackCommand, fallbackCommandID, false
					}
				}
				break
			}
			if consumesValue && index+1 < len(args) {
				index++
			}
			continue
		}

		var next *cobra.Command
		for _, child := range current.Commands() {
			if child.Name() == arg {
				next = child
				break
			}
		}
		if next == nil {
			if len(commandPath) == 0 {
				return root, root.Name(), false
			}
			return current, strings.Join(commandPath, " "), false
		}

		commandPath = append(commandPath, next.Name())
		current = next
	}

	if len(commandPath) == 0 {
		return root, root.Name(), true
	}
	return current, strings.Join(commandPath, " "), true
}

func inferFallbackCommand(root *cobra.Command, args []string) (*cobra.Command, string, bool) {
	command, commandID, exact := inferExactCommand(root, args)
	if !exact {
		return nil, "", false
	}
	if command == nil || command == root {
		return nil, "", false
	}
	return command, commandID, true
}

func inferFallbackHelpCommandID(root *cobra.Command, args []string) (string, bool) {
	for index, arg := range args {
		if arg != "help" {
			continue
		}
		_, targetCommandID, exact := inferExactCommand(root, args[index+1:])
		if !exact {
			return helpCommandID(targetCommandID), true
		}
		return helpCommandID(targetCommandID), true
	}
	return "", false
}

func helpCommandID(targetCommandID string) string {
	if targetCommandID == "" || targetCommandID == "pumble" {
		return "help"
	}
	return "help " + targetCommandID
}

func helpTargetArgs(root *cobra.Command, args []string) []string {
	current := root

	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return nil
		}
		if strings.HasPrefix(arg, "-") {
			known, consumesValue := classifyFlagForCommand(current, arg)
			if !known {
				return nil
			}
			if consumesValue && index+1 < len(args) {
				index++
			}
			continue
		}
		if arg == "help" {
			return args[index+1:]
		}
		return nil
	}

	return nil
}

func classifyFlagForCommand(command *cobra.Command, arg string) (known bool, consumesValue bool) {
	name, hasInlineValue := parseFlagName(arg)
	if name == "" {
		return false, false
	}

	flag := lookupFlag(command, name)
	if flag == nil {
		return false, false
	}
	return true, !hasInlineValue && flag.Value.Type() != "bool"
}

func parseFlagName(arg string) (name string, hasInlineValue bool) {
	if strings.HasPrefix(arg, "--") {
		trimmed := strings.TrimPrefix(arg, "--")
		if trimmed == "" {
			return "", false
		}
		if before, _, found := strings.Cut(trimmed, "="); found {
			return before, true
		}
		return trimmed, false
	}
	if strings.HasPrefix(arg, "-") && len(arg) == 2 {
		return strings.TrimPrefix(arg, "-"), false
	}
	return "", false
}

func lookupFlag(command *cobra.Command, name string) *pflag.Flag {
	if command == nil {
		return nil
	}
	if flag := command.Flags().Lookup(name); flag != nil {
		return flag
	}
	if flag := command.PersistentFlags().Lookup(name); flag != nil {
		return flag
	}
	if flag := command.InheritedFlags().Lookup(name); flag != nil {
		return flag
	}
	return nil
}
