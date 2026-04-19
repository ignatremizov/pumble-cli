package cli

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ignat/pumble-cli/internal/adapters/filehost"
	"github.com/ignat/pumble-cli/internal/adapters/sessionapi"
	"github.com/ignat/pumble-cli/internal/adapters/sessionstore"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func newFileCommand(commandContext *CommandContext) *cobra.Command {
	return newNamespaceCommand("file", "Download or upload files", commandContext,
		newFileDownloadCommand(commandContext),
		newFileUploadCommand(commandContext),
	)
}

func newFileDownloadCommand(commandContext *CommandContext) *cobra.Command {
	var messageID string
	var channelID string
	var channelName string
	var fileID string
	var fileName string
	var fileIndex int
	var outputPath string

	command := &cobra.Command{
		Use:     "download",
		Short:   "Download one visible file",
		Args:    cobra.NoArgs,
		Example: "pumble file download --channel-name bot --message-id m_123 --file-index 1 --output ./design.pdf",
		RunE: func(_ *cobra.Command, _ []string) error {
			client, credentials, err := newAddonClient(commandContext)
			if err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}

			service := files.DownloadService{
				Repository: sessionapi.DownloadMetadataRepository{Addon: client},
				SessionResolver: files.SessionResolutionService{
					Desktop: sessionstore.DesktopResolver{},
					Browser: sessionstore.BrowserResolver{},
				},
				Downloader: filehost.Downloader{},
			}

			result, sessionSource, err := service.Download(commandContext.Context, files.DownloadRequest{
				ChannelID:   channelID,
				ChannelName: channelName,
				MessageID:   messageID,
				FileID:      fileID,
				FileName:    fileName,
				FileIndex:   fileIndex,
				OutputPath:  outputPath,
			})
			if err != nil {
				return commandFailureWithSession(err, output.ModeInspect, output.CredentialSourceValue(string(credentials.Source.Kind)), sessionSource)
			}

			return renderCommandResultWithSession(
				commandContext,
				"file download",
				output.ModeInspect,
				string(credentials.Source.Kind),
				sessionSource,
				result,
			)
		},
	}

	command.Flags().StringVar(&messageID, "message-id", "", "Exact visible message ID")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&fileID, "file-id", "", "Exact visible file ID")
	command.Flags().StringVar(&fileName, "file-name", "", "Exact visible file name")
	command.Flags().IntVar(&fileIndex, "file-index", 0, "1-based visible file index")
	command.Flags().StringVar(&outputPath, "output", "", "Local destination path")
	_ = command.MarkFlagRequired("message-id")
	_ = command.MarkFlagRequired("output")
	return command
}

func newFileUploadCommand(commandContext *CommandContext) *cobra.Command {
	var filePath string
	var text string
	var channelID string
	var channelName string
	var channelTarget string
	var messageID string
	var email string
	var userID string
	var target string

	command := &cobra.Command{
		Use:     "upload",
		Short:   "Upload one file to one supported target",
		Args:    cobra.NoArgs,
		Example: "pumble file upload --channel-name bot --file ./design.pdf --text 'latest draft'",
		RunE: func(_ *cobra.Command, _ []string) error {
			if commandContext.Options.Preview {
				return commandFailure(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StagePreview, "file upload does not support --preview in v1"),
					output.ModePreview,
					nil,
				)
			}

			sessionResolver := files.SessionResolutionService{
				Desktop: sessionstore.DesktopResolver{},
				Browser: sessionstore.BrowserResolver{},
			}
			targetKind := uploadTargetKind(channelID, channelName, channelTarget, messageID, email, userID, target)
			switch targetKind {
			case files.UploadTargetThreadReply:
				addon, credentials, err := newAddonClient(commandContext)
				if err != nil {
					return commandFailure(err, output.ModeLive, nil)
				}
				client := &sessionapi.ThreadReplyUploader{UploadClient: sessionapi.UploadClient{}, Addon: addon}
				credentialSource := output.CredentialSourceValue(string(credentials.Source.Kind))
				result, sessionSource, err := (files.ThreadReplyUploadService{
					Repository:      client,
					SessionResolver: sessionResolver,
				}).Upload(commandContext.Context, files.ThreadReplyUploadRequest{
					FilePath:    filePath,
					Text:        text,
					ChannelID:   channelID,
					ChannelName: channelName,
					MessageID:   messageID,
				})
				if err != nil {
					return commandFailureWithSession(err, output.ModeLive, credentialSource, sessionSource)
				}
				credentialSourceValue := ""
				if credentialSource != nil {
					credentialSourceValue = *credentialSource
				}
				return renderCommandResultWithSession(commandContext, "file upload", output.ModeLive, credentialSourceValue, sessionSource, result)
			case files.UploadTargetDirectMessage:
				uploader := sessionapi.DirectMessageUploader{UploadClient: sessionapi.UploadClient{}}
				var aliasResolver files.DirectMessageUploadTargetResolver
				var credentialSource *string
				if strings.TrimSpace(target) != "" {
					var err error
					aliasResolver, err = newAliasCommandService(commandContext)
					if err != nil {
						return commandFailure(err, output.ModeLive, nil)
					}
				}
				needsAddonLookup, err := directMessageUploadNeedsAddonLookup(commandContext.Context, aliasResolver, email, target)
				if err != nil {
					return commandFailure(err, output.ModeLive, credentialSource)
				}
				if strings.TrimSpace(email) != "" || needsAddonLookup {
					addon, credentials, err := newAddonClient(commandContext)
					if err != nil {
						return commandFailure(err, output.ModeLive, nil)
					}
					uploader.Addon = addon
					credentialSource = output.CredentialSourceValue(string(credentials.Source.Kind))
				}
				result, sessionSource, err := (files.DirectMessageUploadService{
					Repository:      uploader,
					SessionResolver: sessionResolver,
					Targets:         aliasResolver,
				}).Upload(commandContext.Context, files.DirectMessageUploadRequest{
					FilePath: filePath,
					Text:     text,
					Email:    email,
					UserID:   userID,
					Target:   target,
				})
				if err != nil {
					return commandFailureWithSession(err, output.ModeLive, credentialSource, sessionSource)
				}
				credentialSourceValue := ""
				if credentialSource != nil {
					credentialSourceValue = *credentialSource
				}
				return renderCommandResultWithSession(commandContext, "file upload", output.ModeLive, credentialSourceValue, sessionSource, result)
			case files.UploadTargetChannelMessage:
				addon, credentials, err := newAddonClient(commandContext)
				if err != nil {
					return commandFailure(err, output.ModeLive, nil)
				}
				aliasResolver, err := newAliasCommandService(commandContext)
				if err != nil {
					return commandFailure(err, output.ModeLive, output.CredentialSourceValue(string(credentials.Source.Kind)))
				}
				result, sessionSource, err := (files.ChannelMessageUploadService{
					Repository: sessionapi.ChannelMessageUploader{
						UploadClient: sessionapi.UploadClient{},
						Addon:        addon,
					},
					SessionResolver: sessionResolver,
					Targets:         aliasResolver,
				}).Upload(commandContext.Context, files.ChannelMessageUploadRequest{
					FilePath:    filePath,
					Text:        text,
					ChannelID:   channelID,
					ChannelName: channelName,
					Target:      channelTarget,
				})
				if err != nil {
					return commandFailureWithSession(err, output.ModeLive, output.CredentialSourceValue(string(credentials.Source.Kind)), sessionSource)
				}
				return renderCommandResultWithSession(commandContext, "file upload", output.ModeLive, string(credentials.Source.Kind), sessionSource, result)
			default:
				return commandFailure(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "file upload requires exactly one supported target kind"),
					output.ModeLive,
					nil,
				)
			}
		},
	}

	command.Flags().StringVar(&filePath, "file", "", "Local file path to upload")
	command.Flags().StringVar(&text, "text", "", "Message body sent with the file")
	command.Flags().StringVar(&channelID, "channel-id", "", "Exact visible channel ID")
	command.Flags().StringVar(&channelName, "channel-name", "", "Exact visible channel name")
	command.Flags().StringVar(&channelTarget, "channel-target", "", "Canonical or alias-backed channel target")
	command.Flags().StringVar(&messageID, "message-id", "", "Exact visible root message ID for thread replies")
	command.Flags().StringVar(&email, "email", "", "Canonical recipient email for DM uploads")
	command.Flags().StringVar(&userID, "user-id", "", "Canonical recipient user ID for DM uploads")
	command.Flags().StringVar(&target, "target", "", "Canonical or alias-backed recipient target for DM uploads")
	_ = command.MarkFlagRequired("file")
	_ = command.MarkFlagRequired("text")
	return command
}

func directMessageUploadNeedsAddonLookup(
	ctx context.Context,
	aliasResolver files.DirectMessageUploadTargetResolver,
	email string,
	target string,
) (bool, error) {
	if strings.TrimSpace(email) != "" {
		return true, nil
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return false, nil
	}
	if parsed := (targeting.Parser{}).ParseTarget(target); parsed.Status == targeting.StatusResolved && parsed.Selected.Kind == targeting.TargetUser && strings.TrimSpace(parsed.Selected.UserID) != "" {
		return false, nil
	}
	if aliasResolver == nil {
		return true, nil
	}
	resolution, err := aliasResolver.ResolveTargetInput(ctx, target)
	if err != nil {
		return false, err
	}
	switch resolution.Status {
	case targeting.StatusResolved:
		if resolution.Selected.Kind != targeting.TargetUser {
			return false, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message upload requires a user target"),
				map[string]any{"input": target, "resolvedKind": string(resolution.Selected.Kind)},
			)
		}
		return strings.TrimSpace(resolution.Selected.UserID) == "", nil
	case targeting.StatusAmbiguous:
		return false, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "direct-message target matched multiple visible users"),
			map[string]any{"input": target, "matches": resolution.Matches},
		)
	case targeting.StatusInvalid:
		return false, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
			map[string]any{"input": target},
		)
	default:
		return true, nil
	}
}

func uploadTargetKind(
	channelID string,
	channelName string,
	channelTarget string,
	messageID string,
	email string,
	userID string,
	target string,
) files.UploadTargetKind {
	hasThreadSelector := messageID != ""
	hasDMSelector := email != "" || userID != "" || target != ""
	hasChannelSelector := channelID != "" || channelName != "" || channelTarget != ""

	switch {
	case hasThreadSelector && !hasDMSelector && (channelID != "" || channelName != "") && channelTarget == "":
		return files.UploadTargetThreadReply
	case !hasThreadSelector && hasDMSelector && !hasChannelSelector:
		return files.UploadTargetDirectMessage
	case !hasThreadSelector && !hasDMSelector && hasChannelSelector:
		return files.UploadTargetChannelMessage
	default:
		return ""
	}
}
