package discovery_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

type stubUserRepository struct {
	users []discovery.User
}

func (repository stubUserRepository) ListUsers(context.Context) ([]discovery.User, error) {
	return repository.users, nil
}

type stubConversationRepository struct {
	conversations []discovery.Conversation
}

func (repository stubConversationRepository) ListConversations(context.Context) ([]discovery.Conversation, error) {
	return repository.conversations, nil
}

func (repository stubConversationRepository) GetChannel(context.Context, string, string) (discovery.Conversation, error) {
	return discovery.Conversation{}, nil
}

func TestUserServiceListFiltersVisibleUsers(t *testing.T) {
	t.Parallel()

	service := discovery.UserService{
		Repository: stubUserRepository{
			users: []discovery.User{
				{ID: "u_2", Name: "Ben Carter", Email: "ben@example.com"},
				{ID: "u_1", Name: "Ann Morrison", Email: "ann@example.com"},
			},
		},
	}

	result, err := service.ListUsers(context.Background(), discovery.UserListRequest{Query: "ann"})
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	if len(result.Users) != 1 {
		t.Fatalf("ListUsers() users = %d, want 1", len(result.Users))
	}
	if result.Users[0].ID != "u_1" {
		t.Fatalf("ListUsers() first user id = %q, want %q", result.Users[0].ID, "u_1")
	}
	if result.VisibilityScope == "" {
		t.Fatal("ListUsers() visibilityScope empty, want explicit label")
	}
}

func TestUserServiceLookupReturnsAmbiguousForMultipleMatches(t *testing.T) {
	t.Parallel()

	service := discovery.UserService{
		Repository: stubUserRepository{
			users: []discovery.User{
				{ID: "u_1", Name: "Ann Morrison"},
				{ID: "u_2", Name: "Ann Taylor"},
			},
		},
	}

	result, err := service.LookupUser(context.Background(), discovery.UserLookupRequest{Query: "ann"})
	if err != nil {
		t.Fatalf("LookupUser() error = %v", err)
	}
	if result.Status != targeting.StatusAmbiguous {
		t.Fatalf("LookupUser() status = %q, want %q", result.Status, targeting.StatusAmbiguous)
	}
	if len(result.Matches) != 2 {
		t.Fatalf("LookupUser() matches = %d, want 2", len(result.Matches))
	}
}

func TestUserServiceLookupMatchesRenderedDisplayLabel(t *testing.T) {
	t.Parallel()

	service := discovery.UserService{
		Repository: stubUserRepository{
			users: []discovery.User{
				{ID: "u_1", Name: "Ann Morrison", Email: "ann@example.com"},
			},
		},
	}

	result, err := service.LookupUser(context.Background(), discovery.UserLookupRequest{Query: "Ann Morrison <ann@example.com>"})
	if err != nil {
		t.Fatalf("LookupUser() error = %v", err)
	}
	if result.Status != targeting.StatusResolved {
		t.Fatalf("LookupUser() status = %q, want %q", result.Status, targeting.StatusResolved)
	}
	if result.Selected == nil || result.Selected.ID != "u_1" {
		t.Fatalf("LookupUser() selected = %#v, want u_1", result.Selected)
	}
}

func TestConversationServiceListFiltersByKindAndQuery(t *testing.T) {
	t.Parallel()

	service := discovery.ConversationService{
		Repository: stubConversationRepository{
			conversations: []discovery.Conversation{
				{Kind: discovery.ConversationKindChannel, ChannelID: "c_1", ChannelName: "bot", DisplayLabel: "#bot"},
				{Kind: discovery.ConversationKindDM, ConversationID: "dm_1", DisplayLabel: "DM (u_1, u_2)"},
			},
		},
	}

	result, err := service.ListConversations(context.Background(), discovery.ConversationListRequest{
		Kind:  discovery.ConversationKindChannel,
		Query: "bot",
	})
	if err != nil {
		t.Fatalf("ListConversations() error = %v", err)
	}
	if len(result.Conversations) != 1 {
		t.Fatalf("ListConversations() conversations = %d, want 1", len(result.Conversations))
	}
	if result.Conversations[0].ChannelID != "c_1" {
		t.Fatalf("ListConversations() first channelID = %q, want %q", result.Conversations[0].ChannelID, "c_1")
	}
}

func TestUserServiceRequiresRepository(t *testing.T) {
	t.Parallel()

	service := discovery.UserService{}
	_, err := service.ListUsers(context.Background(), discovery.UserListRequest{})
	if err == nil {
		t.Fatal("ListUsers() error = nil, want config invalid error")
	}
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeConfigInvalid || appErr.Stage != coreerrors.StageConfig {
		t.Fatalf("appErr = %#v, want config_invalid/config", appErr)
	}
}

func TestConversationServiceRequiresRepository(t *testing.T) {
	t.Parallel()

	service := discovery.ConversationService{}
	_, err := service.ListConversations(context.Background(), discovery.ConversationListRequest{})
	if err == nil {
		t.Fatal("ListConversations() error = nil, want config invalid error")
	}
	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeConfigInvalid || appErr.Stage != coreerrors.StageConfig {
		t.Fatalf("appErr = %#v, want config_invalid/config", appErr)
	}
}

func TestConversationServiceLookupResolvesExactChannelName(t *testing.T) {
	t.Parallel()

	service := discovery.ConversationService{
		Repository: stubConversationRepository{
			conversations: []discovery.Conversation{
				{Kind: discovery.ConversationKindChannel, ChannelID: "c_1", ChannelName: "bot", DisplayLabel: "#bot"},
				{Kind: discovery.ConversationKindChannel, ChannelID: "c_2", ChannelName: "bots", DisplayLabel: "#bots"},
			},
		},
	}

	result, err := service.LookupConversation(context.Background(), discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindChannel,
		Query: "bot",
	})
	if err != nil {
		t.Fatalf("LookupConversation() error = %v", err)
	}
	if result.Status != targeting.StatusResolved {
		t.Fatalf("LookupConversation() status = %q, want %q", result.Status, targeting.StatusResolved)
	}
	if result.Selected == nil || result.Selected.ChannelID != "c_1" {
		t.Fatalf("LookupConversation() selected = %#v, want channel c_1", result.Selected)
	}
}

func TestConversationServiceLookupResolvesExactDisplayLabelBeforeSubstringFallback(t *testing.T) {
	t.Parallel()

	service := discovery.ConversationService{
		Repository: stubConversationRepository{
			conversations: []discovery.Conversation{
				{Kind: discovery.ConversationKindChannel, ChannelID: "c_1", ChannelName: "bot", DisplayLabel: "#bot"},
				{Kind: discovery.ConversationKindChannel, ChannelID: "c_2", ChannelName: "bot-ops", DisplayLabel: "#bot-ops"},
			},
		},
	}

	result, err := service.LookupConversation(context.Background(), discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindChannel,
		Query: "#bot",
	})
	if err != nil {
		t.Fatalf("LookupConversation() error = %v", err)
	}
	if result.Status != targeting.StatusResolved {
		t.Fatalf("LookupConversation() status = %q, want %q", result.Status, targeting.StatusResolved)
	}
	if result.Selected == nil || result.Selected.ChannelID != "c_1" {
		t.Fatalf("LookupConversation() selected = %#v, want channel c_1", result.Selected)
	}
}

func TestConversationServiceLookupMatchesParticipantEmailAndDisplayName(t *testing.T) {
	t.Parallel()

	service := discovery.ConversationService{
		Repository: stubConversationRepository{
			conversations: []discovery.Conversation{
				{
					Kind:           discovery.ConversationKindDM,
					ConversationID: "dm_1",
					DisplayLabel:   "DM (Ann Morrison <ann@example.com>, Ben Carter <ben@example.com>)",
					Participants: []targeting.ParticipantRef{
						{UserID: "u_1", Email: "ann@example.com", DisplayName: "Ann Morrison"},
						{UserID: "u_2", Email: "ben@example.com", DisplayName: "Ben Carter"},
					},
					ParticipantIDs: []string{"u_1", "u_2"},
				},
			},
		},
	}

	emailResult, err := service.LookupConversation(context.Background(), discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindDM,
		Query: "ann@example.com",
	})
	if err != nil {
		t.Fatalf("LookupConversation(email) error = %v", err)
	}
	if emailResult.Status != targeting.StatusResolved {
		t.Fatalf("LookupConversation(email) status = %q, want %q", emailResult.Status, targeting.StatusResolved)
	}

	nameResult, err := service.LookupConversation(context.Background(), discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindDM,
		Query: "Ann Morrison",
	})
	if err != nil {
		t.Fatalf("LookupConversation(name) error = %v", err)
	}
	if nameResult.Status != targeting.StatusResolved {
		t.Fatalf("LookupConversation(name) status = %q, want %q", nameResult.Status, targeting.StatusResolved)
	}
}

func TestConversationServiceLookupUsesExactParticipantMatchBeforeSubstringFallback(t *testing.T) {
	t.Parallel()

	service := discovery.ConversationService{
		Repository: stubConversationRepository{
			conversations: []discovery.Conversation{
				{
					Kind:           discovery.ConversationKindDM,
					ConversationID: "dm_exact",
					DisplayLabel:   "DM (Ann Morrison <ann@example.com>)",
					Participants: []targeting.ParticipantRef{
						{UserID: "u_1", Email: "ann@example.com", DisplayName: "Ann Morrison"},
					},
					ParticipantIDs: []string{"u_1"},
				},
				{
					Kind:           discovery.ConversationKindDM,
					ConversationID: "dm_substring",
					DisplayLabel:   "DM (Ann AU <ann@example.com.au>)",
					Participants: []targeting.ParticipantRef{
						{UserID: "u_2", Email: "ann@example.com.au", DisplayName: "Ann AU"},
					},
					ParticipantIDs: []string{"u_2"},
				},
			},
		},
	}

	result, err := service.LookupConversation(context.Background(), discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindDM,
		Query: "ann@example.com",
	})
	if err != nil {
		t.Fatalf("LookupConversation() error = %v", err)
	}
	if result.Status != targeting.StatusResolved {
		t.Fatalf("LookupConversation() status = %q, want %q", result.Status, targeting.StatusResolved)
	}
	if result.Selected == nil || result.Selected.ConversationID != "dm_exact" {
		t.Fatalf("LookupConversation() selected = %#v, want exact participant match dm_exact", result.Selected)
	}
}

func TestConversationServiceLookupUsesExactParticipantIDBeforeSubstringFallback(t *testing.T) {
	t.Parallel()

	service := discovery.ConversationService{
		Repository: stubConversationRepository{
			conversations: []discovery.Conversation{
				{
					Kind:           discovery.ConversationKindDM,
					ConversationID: "dm_exact",
					DisplayLabel:   "DM (Ann Morrison)",
					Participants: []targeting.ParticipantRef{
						{UserID: "u_1", DisplayName: "Ann Morrison"},
					},
					ParticipantIDs: []string{"u_1"},
				},
				{
					Kind:           discovery.ConversationKindDM,
					ConversationID: "dm_substring",
					DisplayLabel:   "DM (Team U1 Archive)",
					Participants: []targeting.ParticipantRef{
						{UserID: "u_10", DisplayName: "Ann Archive"},
					},
					ParticipantIDs: []string{"u_10"},
				},
			},
		},
	}

	result, err := service.LookupConversation(context.Background(), discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindDM,
		Query: "u_1",
	})
	if err != nil {
		t.Fatalf("LookupConversation() error = %v", err)
	}
	if result.Status != targeting.StatusResolved {
		t.Fatalf("LookupConversation() status = %q, want %q", result.Status, targeting.StatusResolved)
	}
	if result.Selected == nil || result.Selected.ConversationID != "dm_exact" {
		t.Fatalf("LookupConversation() selected = %#v, want exact participant ID match dm_exact", result.Selected)
	}
}

func TestValidateConversationKindRejectsUnknownValue(t *testing.T) {
	t.Parallel()

	_, err := discovery.ValidateConversationKind(discovery.ConversationKind("dms"))
	if err == nil {
		t.Fatal("ValidateConversationKind() error = nil, want invalid kind error")
	}

	var appErr *coreerrors.Error
	if !coreerrors.As(err, &appErr) {
		t.Fatalf("ValidateConversationKind() error = %T, want *errors.Error", err)
	}
	if appErr.Code != coreerrors.CodeCLIInvalid {
		t.Fatalf("ValidateConversationKind() code = %q, want %q", appErr.Code, coreerrors.CodeCLIInvalid)
	}
}

func TestConversationLookupRenderHumanIncludesCanonicalIDs(t *testing.T) {
	t.Parallel()

	resolved := discovery.ConversationLookupResult{
		Query:  "bot",
		Status: targeting.StatusResolved,
		Selected: &discovery.Conversation{
			Kind:           discovery.ConversationKindChannel,
			ConversationID: "c_123",
			ChannelID:      "c_123",
			ChannelName:    "bot",
			DisplayLabel:   "#bot",
		},
		VisibilityScope: "visible subset only",
	}

	var resolvedOutput strings.Builder
	if err := resolved.RenderHuman(&resolvedOutput); err != nil {
		t.Fatalf("RenderHuman(resolved) error = %v", err)
	}
	if !strings.Contains(resolvedOutput.String(), "id=c_123") {
		t.Fatalf("RenderHuman(resolved) output = %q, want canonical ID", resolvedOutput.String())
	}

	ambiguous := discovery.ConversationLookupResult{
		Query:  "bot",
		Status: targeting.StatusAmbiguous,
		Matches: []discovery.Conversation{
			{
				Kind:           discovery.ConversationKindChannel,
				ConversationID: "c_123",
				ChannelID:      "c_123",
				DisplayLabel:   "#bot",
			},
			{
				Kind:           discovery.ConversationKindChannel,
				ConversationID: "c_456",
				ChannelID:      "c_456",
				DisplayLabel:   "#bot-ops",
			},
		},
		VisibilityScope: "visible subset only",
	}

	var ambiguousOutput strings.Builder
	if err := ambiguous.RenderHuman(&ambiguousOutput); err != nil {
		t.Fatalf("RenderHuman(ambiguous) error = %v", err)
	}
	if !strings.Contains(ambiguousOutput.String(), "id=c_123") || !strings.Contains(ambiguousOutput.String(), "id=c_456") {
		t.Fatalf("RenderHuman(ambiguous) output = %q, want canonical IDs for matches", ambiguousOutput.String())
	}
}

func TestConversationLookupDoesNotMatchChannelParticipants(t *testing.T) {
	t.Parallel()

	service := discovery.ConversationService{
		Repository: stubConversationRepository{
			conversations: []discovery.Conversation{
				{
					Kind:           discovery.ConversationKindChannel,
					ConversationID: "c_shared",
					ChannelID:      "c_shared",
					ChannelName:    "engineering",
					DisplayLabel:   "#engineering",
					Participants: []targeting.ParticipantRef{
						{UserID: "u_ann", Email: "ann@example.com", DisplayName: "Ann"},
					},
					ParticipantIDs: []string{"u_ann"},
				},
				{
					Kind:           discovery.ConversationKindDM,
					ConversationID: "dm_ann",
					DisplayLabel:   "DM (Ann <ann@example.com>)",
					Participants: []targeting.ParticipantRef{
						{UserID: "u_ann", Email: "ann@example.com", DisplayName: "Ann"},
					},
					ParticipantIDs: []string{"u_ann"},
				},
			},
		},
	}

	result, err := service.LookupConversation(context.Background(), discovery.ConversationLookupRequest{
		Kind:  discovery.ConversationKindAll,
		Query: "ann@example.com",
	})
	if err != nil {
		t.Fatalf("LookupConversation() error = %v", err)
	}
	if result.Status != targeting.StatusResolved || result.Selected == nil || result.Selected.ConversationID != "dm_ann" {
		t.Fatalf("LookupConversation() = %#v, want only the DM match", result)
	}
}
