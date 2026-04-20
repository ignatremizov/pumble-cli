package messaging

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// SearchRequest captures one channel-scoped message search request.
type SearchRequest struct {
	Channel ChannelSelector
	Query   string
}

// SearchResult is the channel-search success payload.
type SearchResult struct {
	Channel         ChannelContext     `json:"channel"`
	Query           string             `json:"query"`
	Messages        []InspectedMessage `json:"messages"`
	VisibilityScope string             `json:"visibilityScope"`
}

// RenderHuman renders one search result.
func (result SearchResult) RenderHuman(w io.Writer) error {
	channelLabel := result.Channel.ChannelName
	if channelLabel == "" {
		channelLabel = result.Channel.ChannelID
	}
	if _, err := fmt.Fprintf(w, "Channel search in %s for %q:\n", sanitizeHumanLine(channelLabel), sanitizeHumanLine(result.Query)); err != nil {
		return err
	}
	for _, message := range result.Messages {
		if err := RenderInspectedMessage(w, message); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "Visibility scope: %s\n", sanitizeHumanLine(result.VisibilityScope))
	return err
}

// SearchRepository resolves channels and searches their visible messages.
type SearchRepository interface {
	GetChannel(ctx context.Context, channelID, channelName string) (discovery.Conversation, error)
	SearchChannelMessages(ctx context.Context, selector ChannelSelector, query string) ([]SourceMessage, error)
}

// SearchService returns channel-scoped search results with explicit message references.
type SearchService struct {
	Repository SearchRepository
	Users      UserDirectory
}

// Search fetches visible channel messages matching one scoped query.
func (service SearchService) Search(ctx context.Context, request SearchRequest) (SearchResult, error) {
	if err := request.Channel.Validate(); err != nil {
		return SearchResult{}, err
	}
	query := strings.TrimSpace(request.Query)
	if query == "" {
		return SearchResult{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "search query is required")
	}
	if service.Repository == nil {
		return SearchResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "search repository is required")
	}

	channel, err := service.Repository.GetChannel(ctx, request.Channel.ChannelID, request.Channel.ChannelName)
	if err != nil {
		return SearchResult{}, mapExactChannelLookupError(err, request.Channel)
	}
	if err := ensureChannelSelectorMatchesExact(request.Channel, channel, "history/search require a resolved channel"); err != nil {
		return SearchResult{}, err
	}
	resolvedSelector, err := resolvedChannelSelector(channel)
	if err != nil {
		return SearchResult{}, err
	}
	rawMessages, err := service.Repository.SearchChannelMessages(ctx, resolvedSelector, query)
	if err != nil {
		return SearchResult{}, err
	}

	historyService := HistoryService{Users: service.Users}
	authorDisplays, err := historyService.authorDisplayIndex(ctx)
	if err != nil {
		return SearchResult{}, err
	}

	channelContext := ChannelContext{
		ChannelID:   firstNonEmpty(channel.ChannelID, request.Channel.ChannelID),
		ChannelName: firstNonEmpty(channel.ChannelName, request.Channel.ChannelName),
	}
	messages := make([]InspectedMessage, 0, len(rawMessages))
	for _, rawMessage := range rawMessages {
		if strings.TrimSpace(rawMessage.ID) == "" {
			return SearchResult{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "fetched message is missing a message ID")
		}
		if err := EnsureMessageBelongsToChannel(rawMessage.ChannelID, channel.ChannelID, rawMessage.ID); err != nil {
			return SearchResult{}, err
		}
		messages = append(messages, ShapeInspectedMessage(rawMessage, channelContext, authorDisplays[rawMessage.Author]))
	}

	return SearchResult{
		Channel:         channelContext,
		Query:           query,
		Messages:        messages,
		VisibilityScope: discoveryVisibleScope,
	}, nil
}
