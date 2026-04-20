package cli

import (
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/adapters/configstore"
	"github.com/ignat/pumble-cli/internal/core/auth"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/platform/paths"
)

// Execute builds and runs the CLI root command, then returns the exit code.
func Execute(ctx context.Context, args []string, streams IOStreams) int {
	root, options := NewRootCommand(ctx, streams)
	args = normalizeExplicitHelpArgs(root, args)
	options.RawArgs = append([]string(nil), args...)
	jsonIntent := hasJSONIntent(root, args)
	previewIntentPresent, previewIntentValue := boolFlagIntent(root, args, "preview")
	options.APIKeyProvided = hasAPIKeyIntent(root, args)
	commandID := requestedCommandID(root, args)
	_, explicitHelp := inferExplicitHelpCommandID(root, args)
	if internalHelper := unsupportedInternalHelperCommand(root, args); internalHelper != "" {
		failureCommandID := internalHelper
		if strings.HasPrefix(commandID, "help") {
			failureCommandID = commandID
		}
		err := coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "command is not supported"),
			map[string]any{"command": internalHelper},
		)
		writeError(streams, failureCommandID, output.ModeInspect, err, jsonIntent || options.JSON)
		return coreerrors.ExitCode(err)
	}
	if !explicitHelp {
		if helpTargetCommandID, ok := inferHelpFlagCommandID(root, args); ok {
			if targetArgs := helpFlagTargetArgs(root, args); len(targetArgs) > 0 {
				_, targetCommandID, exact := inferExactCommand(root, targetArgs)
				if !exact {
					failureCommandID := helpCommandID(targetCommandID)
					err := coreerrors.WithDetails(
						coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "help topic is invalid", nil),
						map[string]any{
							"command": failureCommandID,
							"topic":   strings.Join(targetArgs, " "),
						},
					)
					writeError(streams, failureCommandID, output.ModeInspect, err, jsonIntent || options.JSON)
					return coreerrors.ExitCode(err)
				}
				helpTargetCommandID = targetCommandID
			}
			if err := validateGlobalFlagSupport(helpTargetCommandID, &GlobalOptions{
				Preview:        previewIntentPresent && previewIntentValue,
				APIKeyProvided: options.APIKeyProvided,
			}); err != nil {
				writeError(streams, helpCommandID(helpTargetCommandID), output.ModeInspect, err, jsonIntent || options.JSON)
				return coreerrors.ExitCode(err)
			}
		}
	}
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		var handledErr handledCommandError
		if coreerrors.As(err, &handledErr) {
			return 0
		}
		classifiedErr := classifyCLIError(err)
		writeErr := classifiedErr
		var routedErr *commandError
		if coreerrors.As(err, &routedErr) && routedErr != nil {
			writeErr = commandFailureWithSession(classifiedErr, routedErr.mode, routedErr.credentialSource, routedErr.sessionSource)
		}
		writeError(streams, commandID, inferCommandMode(root, args), writeErr, jsonIntent || options.JSON)
		return coreerrors.ExitCode(classifiedErr)
	}

	return 0
}

func normalizeExplicitHelpArgs(root *cobra.Command, args []string) []string {
	if len(args) == 0 || root == nil {
		return args
	}
	helpIndex := explicitHelpArgIndex(root, args)
	if helpIndex < 0 {
		return args
	}
	normalized := append([]string(nil), args[:helpIndex]...)
	normalized = append(normalized, normalizeExplicitHelpTail(root, args[helpIndex:])...)
	return normalized
}

func normalizeExplicitHelpTail(root *cobra.Command, args []string) []string {
	current := root
	normalized := make([]string, 0, len(args))
	afterDoubleDash := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if afterDoubleDash {
			normalized = append(normalized, arg)
			continue
		}
		if arg == "--" {
			afterDoubleDash = true
			normalized = append(normalized, arg)
			continue
		}
		if strings.HasPrefix(arg, "-") {
			flagName, hasInlineValue := parseFlagName(arg)
			known, consumesValue := classifyFlagForCommand(current, arg)
			if known && (flagName == "help" || flagName == "h") && helpFlagEnabled(arg, hasInlineValue) {
				continue
			}
			normalized = append(normalized, arg)
			if known && consumesValue && index+1 < len(args) {
				index++
				normalized = append(normalized, args[index])
			}
			continue
		}
		normalized = append(normalized, arg)
		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	return normalized
}

func explicitHelpArgIndex(root *cobra.Command, args []string) int {
	current := root
	sawPositional := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return -1
		}
		if strings.HasPrefix(arg, "-") {
			if known, consumesValue := classifyFlagForCommand(current, arg); known && consumesValue && index+1 < len(args) {
				index++
			}
			continue
		}
		if strings.TrimSpace(arg) == "help" && !sawPositional {
			return index
		}
		sawPositional = true
		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	return -1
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
			return writeHumanHelp(streams.Out, cmd)
		},
	}

	root.SetContext(ctx)
	root.SetOut(streams.Out)
	root.SetErr(streams.ErrOut)
	defaultHelpFunc := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if options.JSON {
			targetCommand := cmd
			commandID := helpCommandID(commandIDForCommand(root, cmd))
			helpArgs := args
			if len(helpArgs) == 0 && cmd != nil {
				helpArgs = cmd.Flags().Args()
			}
			if cmd != nil && (cmd.Name() == "__help" || cmd.Name() == "help" || cmd.CalledAs() == "help") && len(helpArgs) > 0 {
				if inferred, inferredCommandID, exact := inferExactCommand(root, helpArgs); exact {
					targetCommand = inferred
					commandID = helpCommandID(inferredCommandID)
				}
			}
			_ = writeHelpEnvelope(streams.Out, commandID, output.ModeInspect, targetCommand)
			return
		}
		defaultHelpFunc(cmd, args)
	})
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if !options.Help {
			return validateGlobalFlagSupport(validationCommandID(root, cmd, options.RawArgs), options)
		}
		targetArgs := helpFlagTargetArgs(root, options.RawArgs)
		var (
			targetCommand   *cobra.Command
			targetCommandID string
			err             error
		)
		if len(targetArgs) > 0 {
			var exact bool
			targetCommand, targetCommandID, exact = inferExactCommand(root, targetArgs)
			if !exact {
				return coreerrors.WithDetails(
					coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "help topic is invalid", nil),
					map[string]any{
						"command": helpCommandID(targetCommandID),
						"topic":   strings.Join(targetArgs, " "),
					},
				)
			}
		} else {
			targetCommand, targetCommandID, err = resolveHelpFlagTarget(root, cmd)
			if err != nil {
				return err
			}
		}
		if err := validateGlobalFlagSupport(targetCommandID, options); err != nil {
			return err
		}
		if options.JSON {
			if err := writeHelpEnvelope(
				streams.Out,
				helpCommandID(targetCommandID),
				output.ModeInspect,
				targetCommand,
			); err != nil {
				return err
			}
		} else if err := writeHumanHelp(streams.Out, targetCommand); err != nil {
			return err
		}
		return handledCommandError{}
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().BoolVar(&options.JSON, "json", false, "Return structured JSON output")
	root.PersistentFlags().BoolVar(&options.Preview, "preview", false, "Resolve and validate but stop before remote mutation")
	root.PersistentFlags().BoolVarP(&options.Help, "help", "h", false, "Help for any command")
	root.PersistentFlags().StringVar(&options.ConfigDir, "config-dir", "", "Override the default XDG config directory")
	root.PersistentFlags().StringVar(&options.APIKey, "api-key", "", "Override the active API key for this invocation")
	root.SetHelpCommand(newHelpCommand(root, commandContext))

	root.AddCommand(
		newConfigCommand(commandContext),
		newAliasCommand(commandContext),
		newUserCommand(commandContext),
		newConversationCommand(commandContext),
		newMessageCommand(commandContext),
		newThreadCommand(commandContext),
		newReactionCommand(commandContext),
		newFileCommand(commandContext),
	)

	return root, options
}

func unsupportedInternalHelperCommand(root *cobra.Command, args []string) string {
	positionals := make([]string, 0, len(args))
	current := root
	afterDoubleDash := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		arg = strings.TrimSpace(arg)
		if afterDoubleDash {
			break
		}
		if arg == "--" {
			afterDoubleDash = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			if known, consumesValue := classifyFlagForCommand(current, arg); known && consumesValue && index+1 < len(args) {
				index++
			}
			continue
		}
		positionals = append(positionals, arg)
		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	if len(positionals) == 0 {
		return ""
	}
	switch positionals[0] {
	case "__complete", "__completeNoDesc", "__help":
		return positionals[0]
	case "help":
		if len(positionals) > 1 {
			switch positionals[1] {
			case "__complete", "__completeNoDesc", "__help":
				return positionals[1]
			}
		}
	}
	return ""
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
			return writeHumanHelp(commandContext.Streams.Out, command)
		},
	}
	cmd.AddCommand(children...)

	return cmd
}

func newHelpCommand(root *cobra.Command, commandContext *CommandContext) *cobra.Command {
	return &cobra.Command{
		Use:                "help [command...]",
		Short:              "Help about any command",
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
		RunE: func(_ *cobra.Command, args []string) error {
			if err := validateExplicitHelpArgs(root, args); err != nil {
				return err
			}
			targetArgs := normalizeHelpTopicArgs(root, args)
			targetCommand, targetCommandID, exact := inferExactCommand(root, targetArgs)
			if !exact {
				failureCommandID := helpCommandID(strings.Join(targetArgs, " "))
				if strings.TrimSpace(strings.Join(targetArgs, " ")) == "" {
					failureCommandID = helpCommandID(targetCommandID)
				}
				return coreerrors.WithDetails(
					coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "help topic is invalid", nil),
					map[string]any{
						"command": failureCommandID,
						"topic":   strings.Join(targetArgs, " "),
					},
				)
			}
			previewPresent, previewValue := boolFlagIntent(root, commandContext.Options.RawArgs, "preview")
			if err := validateGlobalFlagSupport(targetCommandID, &GlobalOptions{
				Preview:        previewPresent && previewValue,
				APIKeyProvided: hasAPIKeyIntent(root, commandContext.Options.RawArgs),
			}); err != nil {
				return err
			}
			if hasJSONIntent(root, commandContext.Options.RawArgs) {
				return writeHelpEnvelope(
					commandContext.Streams.Out,
					helpCommandID(targetCommandID),
					output.ModeInspect,
					targetCommand,
				)
			}
			return writeHumanHelp(commandContext.Streams.Out, targetCommand)
		},
	}
}

func writeHumanHelp(w interface{ Write([]byte) (int, error) }, command *cobra.Command) error {
	if command == nil {
		return outputWriteError{err: io.ErrClosedPipe}
	}
	_, err := w.Write([]byte(command.UsageString()))
	if err != nil {
		return outputWriteError{err: err}
	}
	return nil
}

func validateGlobalFlagSupport(commandID string, options *GlobalOptions) error {
	if options == nil {
		return nil
	}
	commandID = strings.TrimSpace(commandID)
	if options.Preview && !previewSupportedCommand(commandID) {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StagePreview, "--preview is not supported for this command")
	}
	if options.APIKeyProvided && !apiKeySupportedCommand(commandID) {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "--api-key is not supported for this command")
	}
	return nil
}

func validationCommandID(root, cmd *cobra.Command, args []string) string {
	if cmd == nil {
		return root.Name()
	}
	if cmd.Name() == "help" || cmd.Name() == "__help" || cmd.CalledAs() == "help" || cmd.CommandPath() == "pumble help" {
		targetArgs := helpTargetArgs(root, args)
		if len(targetArgs) > 0 {
			_, targetCommandID, _ := inferExactCommand(root, targetArgs)
			if strings.TrimSpace(targetCommandID) != "" {
				return targetCommandID
			}
		}
		return root.Name()
	}
	return commandIDForCommand(root, cmd)
}

func previewSupportedCommand(commandID string) bool {
	switch commandID {
	case "message send-dm", "message send-dm-group", "message send-channel", "message reply", "message edit", "message delete", "reaction add", "reaction remove":
		return true
	default:
		return false
	}
}

func apiKeySupportedCommand(commandID string) bool {
	switch commandID {
	case "config show", "config validate",
		"user list", "user lookup",
		"conversation list", "conversation lookup",
		"message send-dm", "message send-dm-group", "message send-channel",
		"message history", "message search", "message reply", "message edit", "message delete",
		"thread get", "reaction add", "reaction remove",
		"file download", "file upload":
		return true
	default:
		return false
	}
}

func resolveHelpFlagTarget(root, cmd *cobra.Command) (*cobra.Command, string, error) {
	if cmd == nil {
		return root, commandIDForCommand(root, root), nil
	}
	args := cmd.Flags().Args()
	if len(args) == 0 {
		return cmd, commandIDForCommand(root, cmd), nil
	}
	targetArgs := append(strings.Fields(commandIDForCommand(root, cmd)), args...)
	targetCommand, targetCommandID, exact := inferExactCommand(root, targetArgs)
	if !exact {
		return nil, "", coreerrors.WithDetails(
			coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "help topic is invalid", nil),
			map[string]any{
				"command": helpCommandID(targetCommandID),
				"topic":   strings.Join(targetArgs, " "),
			},
		)
	}
	return targetCommand, targetCommandID, nil
}

func helpFlagTargetArgs(root *cobra.Command, args []string) []string {
	current := root
	commandPath := make([]string, 0, 4)
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			flagName, hasInlineValue := parseFlagName(arg)
			known, consumesValue := classifyFlagForCommand(current, arg)
			if (flagName == "help" || flagName == "h") && known && helpFlagEnabled(arg, hasInlineValue) {
				remaining := append(append([]string(nil), commandPath...), args[index+1:]...)
				return normalizeHelpTopicArgs(root, remaining)
			}
			if known && consumesValue && index+1 < len(args) {
				index++
			} else if !known && !hasInlineValue && flagName != "" && index+1 < len(args) && descendantFlagConsumesValue(current, flagName) {
				index++
			}
			continue
		}
		commandPath = append(commandPath, arg)
		if next := childCommand(current, arg); next != nil {
			commandPath[len(commandPath)-1] = next.Name()
			current = next
		}
	}
	return nil
}

func normalizeHelpTopicArgs(root *cobra.Command, args []string) []string {
	current := root
	topic := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			if known, consumesValue := classifyFlagForCommand(current, arg); known {
				if consumesValue && index+1 < len(args) {
					index++
				}
				continue
			}
			if shouldConsumeUnknownHelpOperand(root, args[index:]) {
				index++
			}
			continue
		}
		topic = append(topic, arg)
		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	return topic
}

func writeHelpEnvelope(w interface{ Write([]byte) (int, error) }, command string, mode output.Mode, target *cobra.Command) error {
	payload := map[string]any{
		"topic":                command,
		"usage":                normalizedCommandUsage(target),
		"short":                target.Short,
		"availableSubcommands": visibleCommandNames(target.Commands()),
	}
	envelope := output.SuccessEnvelope(command, mode, nil, nil, payload)
	raw, err := output.MarshalJSONBytes(envelope)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	_, err = w.Write(raw)
	if err != nil {
		return outputWriteError{err: err}
	}
	return nil
}

func normalizedCommandUsage(target *cobra.Command) string {
	if target == nil {
		return "pumble"
	}
	usage := strings.TrimSpace(target.UseLine())
	if usage == "" {
		return "pumble"
	}
	usage = strings.ReplaceAll(usage, " [flags]", "")
	if len(visibleCommandNames(target.Commands())) > 0 && !strings.Contains(usage, "[command") {
		usage += " [command]"
	}
	return usage
}

func writePlaceholderEnvelope(w interface{ Write([]byte) (int, error) }, command string, mode output.Mode, subcommands []*cobra.Command) error {
	payload := map[string]any{
		"status":               "placeholder",
		"message":              "Select a concrete subcommand.",
		"availableSubcommands": visibleCommandNames(subcommands),
	}
	envelope := output.SuccessEnvelope(command, mode, nil, nil, payload)
	raw, err := output.MarshalJSONBytes(envelope)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	_, err = w.Write(raw)
	if err != nil {
		return outputWriteError{err: err}
	}
	return nil
}

func visibleCommandNames(subcommands []*cobra.Command) []string {
	names := make([]string, 0, len(subcommands))
	seen := make(map[string]struct{}, len(subcommands))
	for _, command := range subcommands {
		if command.Hidden {
			continue
		}
		name := command.Name()
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

func hasJSONIntent(root *cobra.Command, args []string) bool {
	current := root
	present := false
	value := false
	invalid := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			flagName, hasInlineValue := parseFlagName(arg)
			if flagName == "" {
				continue
			}
			flag := lookupFlag(current, flagName)
			if flagName == "json" && flag != nil {
				present = true
				invalid = false
				if hasInlineValue {
					rawValue := strings.TrimSpace(strings.TrimPrefix(arg, "--"+flagName+"="))
					parsed, err := strconv.ParseBool(rawValue)
					if err != nil {
						invalid = true
						value = false
						continue
					}
					value = parsed
					continue
				}
				value = true
				continue
			}
			if known, consumesValue := classifyFlagForCommand(current, arg); consumesValue && known && index+1 < len(args) {
				index++
			}
			continue
		}
		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	return present && (value || invalid)
}

func requestedCommandID(root *cobra.Command, args []string) string {
	if commandID, ok := inferHelpFlagCommandID(root, args); ok {
		targetArgs := helpFlagTargetArgs(root, args)
		if len(targetArgs) == 0 {
			return helpCommandID(commandID)
		}
		_, targetCommandID, exact := inferExactCommand(root, targetArgs)
		if exact {
			return helpCommandID(targetCommandID)
		}
		if targetCommandID == root.Name() {
			return helpCommandID(strings.Join(targetArgs, " "))
		}
		return helpCommandID(targetCommandID)
	}
	if helpID, ok := inferExplicitHelpCommandID(root, args); ok {
		return helpID
	}
	command, commandID := inferRequestedCommand(root, args)
	if command != nil && (command.Name() == "help" || command.Name() == "__help") {
		_, targetCommandID := inferRequestedCommand(root, helpTargetArgs(root, args))
		return helpCommandID(targetCommandID)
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
				if fallbackCommand, fallbackCommandID, ok := inferFallbackCommand(current, args[index:], commandPath); ok {
					return fallbackCommand, fallbackCommandID, false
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

func inferFallbackCommand(current *cobra.Command, args []string, commandPath []string) (*cobra.Command, string, bool) {
	if current == nil {
		return nil, "", false
	}
	path := append([]string(nil), commandPath...)
	cursor := current
	found := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			flagName, hasInlineValue := parseFlagName(arg)
			if !hasInlineValue && flagName != "" && index+1 < len(args) && descendantFlagConsumesValue(cursor, flagName) {
				index++
			}
			continue
		}
		if next := childCommand(cursor, arg); next != nil {
			cursor = next
			path = append(path, next.Name())
			found = true
		}
	}
	if !found {
		return nil, "", false
	}
	return cursor, strings.Join(path, " "), true
}

func inferExplicitHelpCommandID(root *cobra.Command, args []string) (string, bool) {
	helpIndex := explicitHelpArgIndex(root, args)
	if helpIndex < 0 {
		return "", false
	}
	targetArgs := normalizeHelpTopicArgs(root, args[helpIndex+1:])
	if len(targetArgs) == 0 {
		return helpCommandID(""), true
	}
	_, targetCommandID, exact := inferExactCommand(root, targetArgs)
	if exact {
		return helpCommandID(targetCommandID), true
	}
	if targetCommandID == root.Name() {
		return helpCommandID(strings.Join(targetArgs, " ")), true
	}
	return helpCommandID(targetCommandID), true
}

func validateExplicitHelpArgs(root *cobra.Command, args []string) error {
	current := root
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return nil
		}
		if strings.HasPrefix(arg, "-") {
			flagName, hasInlineValue := parseFlagName(arg)
			known, consumesValue := classifyFlagForCommand(current, arg)
			if known {
				flag := lookupFlag(current, flagName)
				if flag != nil && flag.Value.Type() == "bool" && hasInlineValue {
					if _, err := strconv.ParseBool(strings.TrimSpace(strings.TrimPrefix(arg, "--"+flagName+"="))); err != nil {
						return coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, err.Error(), err)
					}
				}
				if consumesValue {
					if index+1 >= len(args) {
						return coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, missingFlagValueMessage(arg, flagName), nil)
					}
					index++
				}
				continue
			}
			if current != root && flagName != "" && descendantFlagConsumesValue(current, flagName) {
				if hasInlineValue {
					continue
				}
				if index+1 < len(args) {
					index++
					continue
				}
				return coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, missingFlagValueMessage(arg, flagName), nil)
			}
			return coreerrors.Wrap(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "unknown flag: "+arg, nil)
		}
		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	return nil
}

func missingFlagValueMessage(originalArg, flagName string) string {
	if strings.HasPrefix(strings.TrimSpace(originalArg), "--") {
		return "flag needs an argument: --" + strings.TrimSpace(flagName)
	}
	return "flag needs an argument: " + strings.TrimSpace(originalArg)
}

func shouldConsumeUnknownHelpOperand(root *cobra.Command, args []string) bool {
	if len(args) < 2 || strings.HasPrefix(args[1], "-") {
		return false
	}
	_, targetCommandID, exact := inferExactCommand(root, args[2:])
	return exact || targetCommandID != root.Name()
}

func inferHelpFlagCommandID(root *cobra.Command, args []string) (string, bool) {
	current := root
	active := false
	activeCommandID := ""
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			flagName, hasInlineValue := parseFlagName(arg)
			if flagName == "" {
				continue
			}
			if flagName == "help" || flagName == "h" {
				enabled := helpFlagEnabled(arg, hasInlineValue)
				if current != nil && current.Name() == "help" {
					_, targetCommandID := inferRequestedCommand(root, helpTargetArgs(root, args))
					active = enabled
					activeCommandID = targetCommandID
				} else {
					active = enabled
					activeCommandID = commandIDForCommand(root, current)
				}
				continue
			}
			if known, consumesValue := classifyFlagForCommand(current, arg); known && consumesValue && index+1 < len(args) {
				index++
			}
			continue
		}
		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	if !active {
		return "", false
	}
	return activeCommandID, true
}

func helpCommandID(targetCommandID string) string {
	if targetCommandID == "" || targetCommandID == "pumble" {
		return "help"
	}
	return "help " + targetCommandID
}

func helpFlagEnabled(arg string, hasInlineValue bool) bool {
	if !hasInlineValue {
		return true
	}
	_, value, found := strings.Cut(strings.TrimSpace(arg), "=")
	if !found {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "t", "true", "y", "yes", "on":
		return true
	default:
		return false
	}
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
				continue
			}
			if consumesValue && index+1 < len(args) {
				index++
			}
			continue
		}
		if arg == "help" {
			return normalizeHelpTopicArgs(root, args[index+1:])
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

func descendantFlagConsumesValue(command *cobra.Command, name string) bool {
	if command == nil || strings.TrimSpace(name) == "" {
		return false
	}
	for _, child := range command.Commands() {
		if child.Hidden {
			continue
		}
		if flag := lookupFlag(child, name); flag != nil && flag.Value.Type() != "bool" {
			return true
		}
		if descendantFlagConsumesValue(child, name) {
			return true
		}
	}
	return false
}

func newAddonClient(commandContext *CommandContext) (*addonapi.Client, auth.ActiveCredentials, error) {
	configDir, err := paths.ConfigDir(commandContext.Options.ConfigDir)
	if err != nil {
		return nil, auth.ActiveCredentials{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "failed to resolve config directory", err)
	}

	store := configstore.NewStore(configDir, time.Now)
	selector := auth.Selector{
		EnvAPIKey:    commandContext.Options.APIKey,
		EnvAPIKeySet: commandContext.Options.APIKeyProvided,
		Saved:        configstore.NewCredentialStore(store),
	}
	credentials, err := selector.Select(commandContext.Context)
	if err != nil {
		return nil, auth.ActiveCredentials{}, err
	}
	if credentials.Profile == nil {
		profile, profileErr := loadOptionalSavedProfile(commandContext.Context, store)
		if profileErr != nil {
			return nil, credentials, &commandError{
				err:              profileErr,
				credentialSource: output.CredentialSourceValue(string(credentials.Source.Kind)),
			}
		} else if profile != nil {
			credentials.Profile = profile
		}
	}

	client := addonapi.NewClient(addonapi.Options{Credential: credentials})
	return client, credentials, nil
}

func loadOptionalSavedProfile(ctx context.Context, store *configstore.Store) (*auth.Profile, error) {
	if err := validateOptionalSavedProfileDir(store); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(store.ProfilePath()); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect saved profile", err)
	}
	profile, err := store.LoadProfile(ctx)
	if err == nil {
		return profile, nil
	}

	var appErr *coreerrors.Error
	if coreerrors.As(err, &appErr) && appErr != nil && appErr.Cause != nil && os.IsNotExist(appErr.Cause) {
		return nil, nil
	}

	return nil, err
}

func validateOptionalSavedProfileDir(store *configstore.Store) error {
	if store == nil {
		return nil
	}
	if _, err := os.Lstat(store.Dir()); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return coreerrors.Wrap(coreerrors.CodeCredentialStorage, coreerrors.StageConfig, "failed to inspect config directory", err)
	}
	return store.ValidateDirPermissions()
}

func inferCommandMode(root *cobra.Command, args []string) output.Mode {
	commandID := requestedCommandID(root, args)
	if commandID == "config validate" {
		return output.ModeValidate
	}
	if isMutationCommand(commandID) {
		if hasPreviewModeIntent(root, args) {
			return output.ModePreview
		}
		return output.ModeLive
	}
	return output.ModeInspect
}

func hasPreviewModeIntent(root *cobra.Command, args []string) bool {
	current := root
	present := false
	value := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			flagName, hasInlineValue := parseFlagName(arg)
			flag := lookupFlag(current, flagName)
			if flagName == "preview" && flag != nil {
				if hasInlineValue {
					rawValue := strings.TrimSpace(strings.TrimPrefix(arg, "--"+flagName+"="))
					if parsed, err := strconv.ParseBool(rawValue); err == nil {
						present = true
						value = parsed
						continue
					}
					present = true
					value = true
					continue
				}
				present = true
				value = true
				continue
			}
			if known, consumesValue := classifyFlagForCommand(current, arg); known && consumesValue && index+1 < len(args) {
				index++
			}
			continue
		}
		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	return present && value
}

func isMutationCommand(commandID string) bool {
	switch commandID {
	case "message send-dm",
		"message send-dm-group",
		"message send-channel",
		"message reply",
		"message edit",
		"message delete",
		"reaction add",
		"reaction remove",
		"file upload":
		return true
	default:
		return false
	}
}

func renderCommandResult(commandContext *CommandContext, command string, mode output.Mode, credentialSource string, result any) error {
	return renderCommandResultWithSession(commandContext, command, mode, credentialSource, nil, result)
}

func renderCommandResultWithSession(
	commandContext *CommandContext,
	command string,
	mode output.Mode,
	credentialSource string,
	sessionSource *output.SessionSource,
	result any,
) error {
	if commandContext.Options.JSON {
		return writeSuccessEnvelope(commandContext, command, mode, credentialSource, sessionSource, result)
	}
	return output.DefaultHumanRenderer{}.Render(commandContext.Streams.Out, result)
}

func writeSuccessEnvelope(
	commandContext *CommandContext,
	command string,
	mode output.Mode,
	credentialSource string,
	sessionSource *output.SessionSource,
	result any,
) error {
	envelope := output.SuccessEnvelope(command, mode, output.CredentialSourceValue(credentialSource), sessionSource, result)
	raw, err := output.MarshalJSONBytes(envelope)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	_, err = commandContext.Streams.Out.Write(raw)
	if err != nil {
		return outputWriteError{err: err}
	}
	return nil
}

func hasAPIKeyIntent(root *cobra.Command, args []string) bool {
	return stringFlagIntent(root, args, "api-key")
}

func boolFlagIntent(root *cobra.Command, args []string, name string) (bool, bool) {
	current := root
	present := false
	value := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			flagName, hasInlineValue := parseFlagName(arg)
			if flagName == "" {
				continue
			}
			flag := lookupFlag(current, flagName)
			if flagName == name && flag != nil {
				if hasInlineValue {
					rawValue := strings.TrimSpace(strings.TrimPrefix(arg, "--"+flagName+"="))
					parsed, err := strconv.ParseBool(rawValue)
					if err == nil {
						present = true
						value = parsed
						continue
					}
					present = true
					value = false
					continue
				}
				present = true
				value = true
				continue
			}
			if known, consumesValue := classifyFlagForCommand(current, arg); consumesValue && known && index+1 < len(args) {
				index++
			}
			continue
		}

		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	return present, value
}

func stringFlagIntent(root *cobra.Command, args []string, name string) bool {
	current := root
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") {
			flagName, _ := parseFlagName(arg)
			if flagName == "" {
				continue
			}
			flag := lookupFlag(current, flagName)
			if flagName == name && flag != nil {
				return true
			}
			if known, consumesValue := classifyFlagForCommand(current, arg); consumesValue && known && index+1 < len(args) {
				index++
			}
			continue
		}

		if next := childCommand(current, arg); next != nil {
			current = next
		}
	}
	return false
}

func childCommand(current *cobra.Command, name string) *cobra.Command {
	if current == nil {
		return nil
	}
	for _, child := range current.Commands() {
		if child.Name() == name {
			return child
		}
	}
	return nil
}

func commandIDForCommand(root, command *cobra.Command) string {
	if command == nil || command == root {
		return root.Name()
	}
	path := strings.TrimSpace(command.CommandPath())
	path = strings.TrimPrefix(path, root.Name())
	path = strings.TrimSpace(path)
	if path == "" {
		return root.Name()
	}
	return path
}
