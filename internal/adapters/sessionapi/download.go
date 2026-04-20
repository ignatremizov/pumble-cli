package sessionapi

import (
	"context"

	"github.com/ignat/pumble-cli/internal/adapters/addonapi"
	"github.com/ignat/pumble-cli/internal/core/discovery"
	"github.com/ignat/pumble-cli/internal/core/files"
	"github.com/ignat/pumble-cli/internal/core/messaging"
)

// DownloadMetadataRepository bridges addon-backed message inspection into the file-download workflow.
type DownloadMetadataRepository struct {
	Addon *addonapi.Client
}

// GetChannel resolves one visible channel through the addon API.
func (repository DownloadMetadataRepository) GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error) {
	return repository.Addon.GetChannel(ctx, channelID, channelName)
}

// FetchMessage resolves one visible message and projects only the file-bearing fields used by download.
func (repository DownloadMetadataRepository) FetchMessage(ctx context.Context, channelID, channelName, messageID string) (files.SourceMessageSnapshot, error) {
	selector := messaging.ChannelSelector{ChannelName: channelName}
	if channelID != "" {
		selector = messaging.ChannelSelector{ChannelID: channelID}
	}
	message, err := repository.Addon.FetchMessage(ctx, selector, messageID)
	if err != nil {
		return files.SourceMessageSnapshot{}, err
	}

	return files.SourceMessageSnapshot{
		ID:          message.ID,
		ChannelID:   message.ChannelID,
		Files:       message.Files,
		Attachments: message.Attachments,
	}, nil
}
