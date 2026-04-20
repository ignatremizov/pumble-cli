package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/ignat/pumble-cli/internal/adapters/filehost"
	"github.com/ignat/pumble-cli/internal/adapters/sessionapi"
	"github.com/ignat/pumble-cli/internal/adapters/sessionstore"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/output"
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
		Use:     "download (--channel-id <id> | --channel-name <name>) --message-id <id> (--file-id <id> | --file-name <name> | --file-index <n>) --output <path>",
		Short:   "Download one visible file",
		Args:    cobra.NoArgs,
		Example: "pumble file download --channel-name bot --message-id m_123 --file-index 1 --output ./design.pdf",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := files.ValidateDownloadRequest(files.DownloadRequest{
				ChannelID:   channelID,
				ChannelName: channelName,
				MessageID:   messageID,
				FileID:      fileID,
				FileName:    fileName,
				FileIndex:   fileIndex,
				OutputPath:  outputPath,
			}); err != nil {
				return commandFailure(err, output.ModeInspect, nil)
			}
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
		Use:     "upload (((--channel-id <id> | --channel-name <name>) [--message-id <id>]) | --channel-target <target> | --email <email> | --user-id <id> | --target <target>) --file <path> [--text <text>]",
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
			if _, err := files.ValidateLocalInput(filePath); err != nil {
				appErr := coreerrors.ToError(err)
				if appErr.Details == nil {
					appErr.Details = map[string]any{}
				}
				appErr.Details["uploadStage"] = string(files.UploadStageValidateLocal)
				return commandFailure(appErr, output.ModeLive, nil)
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
				var aliasResolver files.DirectMessageUploadTargetResolver
				if strings.TrimSpace(target) != "" {
					aliasService, err := prepareDirectMessageAliasResolver(commandContext, target)
					if err != nil {
						return commandFailure(err, output.ModeLive, nil)
					}
					if aliasService != nil {
						aliasResolver = aliasService
					}
				}
				addon, credentials, err := newAddonClient(commandContext)
				if err != nil {
					return commandFailure(err, output.ModeLive, nil)
				}
				result, sessionSource, err := (files.DirectMessageUploadService{
					Repository: sessionapi.DirectMessageUploader{
						UploadClient: sessionapi.UploadClient{},
						Addon:        addon,
					},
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
					return commandFailureWithSession(err, output.ModeLive, output.CredentialSourceValue(string(credentials.Source.Kind)), sessionSource)
				}
				return renderCommandResultWithSession(commandContext, "file upload", output.ModeLive, string(credentials.Source.Kind), sessionSource, result)
			case files.UploadTargetChannelMessage:
				addon, credentials, err := newAddonClient(commandContext)
				if err != nil {
					return commandFailure(err, output.ModeLive, nil)
				}
				aliasService, err := prepareChannelAliasResolver(commandContext, channelTarget)
				if err != nil {
					return commandFailure(err, output.ModeLive, output.CredentialSourceValue(string(credentials.Source.Kind)))
				}
				var aliasResolver files.ChannelUploadTargetResolver
				if aliasService != nil {
					aliasResolver = aliasService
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
	return command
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
	channelID = strings.TrimSpace(channelID)
	channelName = strings.TrimSpace(channelName)
	channelTarget = strings.TrimSpace(channelTarget)
	messageID = strings.TrimSpace(messageID)
	email = strings.TrimSpace(email)
	userID = strings.TrimSpace(userID)
	target = strings.TrimSpace(target)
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
