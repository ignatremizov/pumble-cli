package discovery

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

const visibleScopeLabel = "visible subset only"

// User is one visibility-scoped workspace user returned by discovery.
type User struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId,omitempty"`
	Email       string `json:"email,omitempty"`
	Name        string `json:"name,omitempty"`
	Title       string `json:"title,omitempty"`
	Role        string `json:"role,omitempty"`
	Status      string `json:"status,omitempty"`
	IsAddonBot  bool   `json:"isAddonBot,omitempty"`
	IsPumbleBot bool   `json:"isPumbleBot,omitempty"`
}

// DisplayLabel returns one safe human-readable label for the user.
func (user User) DisplayLabel() string {
	name := strings.TrimSpace(user.Name)
	email := strings.TrimSpace(user.Email)

	switch {
	case name != "" && email != "":
		return fmt.Sprintf("%s <%s>", name, email)
	case name != "":
		return name
	case email != "":
		return email
	case user.ID != "":
		return user.ID
	default:
		return "<unknown user>"
	}
}

// UserRepository lists visible users from the active addon context.
type UserRepository interface {
	ListUsers(ctx context.Context) ([]User, error)
}

// UserListRequest captures list-user filters.
type UserListRequest struct {
	Query string
}

// UserListResult is the human- and JSON-renderable user-list output.
type UserListResult struct {
	Query           string `json:"query,omitempty"`
	Users           []User `json:"users"`
	VisibilityScope string `json:"visibilityScope"`
}

// RenderHuman renders one user-list result.
func (result UserListResult) RenderHuman(w io.Writer) error {
	if _, err := fmt.Fprintln(w, "Users:"); err != nil {
		return err
	}
	for _, user := range result.Users {
		if _, err := fmt.Fprintf(w, "- %s [id=%s]\n", user.DisplayLabel(), user.ID); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "Visibility scope: %s\n", result.VisibilityScope)
	return err
}

// UserLookupRequest captures one user-lookup query.
type UserLookupRequest struct {
	Query string
}

// UserLookupResult is the user-lookup output.
type UserLookupResult struct {
	Query           string                      `json:"query"`
	Status          targeting.ResolutionStatus  `json:"status"`
	Resolution      *targeting.ResolutionResult `json:"resolution,omitempty"`
	Selected        *User                       `json:"selected,omitempty"`
	Matches         []User                      `json:"matches,omitempty"`
	VisibilityScope string                      `json:"visibilityScope"`
}

// RenderHuman renders one user-lookup result.
func (result UserLookupResult) RenderHuman(w io.Writer) error {
	switch result.Status {
	case targeting.StatusResolved:
		if result.Selected != nil {
			if _, err := fmt.Fprintf(w, "Resolved user: %s [id=%s]\n", result.Selected.DisplayLabel(), result.Selected.ID); err != nil {
				return err
			}
		}
	case targeting.StatusAmbiguous:
		if _, err := fmt.Fprintf(w, "Multiple visible users matched %q:\n", result.Query); err != nil {
			return err
		}
		for _, user := range result.Matches {
			if _, err := fmt.Fprintf(w, "- %s [id=%s]\n", user.DisplayLabel(), user.ID); err != nil {
				return err
			}
		}
	case targeting.StatusNotFound:
		if _, err := fmt.Fprintf(w, "No visible user matched %q\n", result.Query); err != nil {
			return err
		}
	default:
		if _, err := fmt.Fprintf(w, "User lookup status: %s\n", result.Status); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "Visibility scope: %s\n", result.VisibilityScope)
	return err
}

// UserService lists and looks up visible users.
type UserService struct {
	Repository UserRepository
}

// ListUsers returns visible users filtered by the optional query.
func (service UserService) ListUsers(ctx context.Context, request UserListRequest) (UserListResult, error) {
	if service.Repository == nil {
		return UserListResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "user repository is required")
	}
	users, err := service.Repository.ListUsers(ctx)
	if err != nil {
		return UserListResult{}, err
	}

	query := strings.TrimSpace(request.Query)
	filtered := filterUsers(users, query)
	slices.SortStableFunc(filtered, compareUsers)

	return UserListResult{
		Query:           query,
		Users:           filtered,
		VisibilityScope: visibleScopeLabel,
	}, nil
}

// LookupUser narrows one query to one visible user or an ambiguity-safe result.
func (service UserService) LookupUser(ctx context.Context, request UserLookupRequest) (UserLookupResult, error) {
	if service.Repository == nil {
		return UserLookupResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "user repository is required")
	}
	users, err := service.Repository.ListUsers(ctx)
	if err != nil {
		return UserLookupResult{}, err
	}

	query := strings.TrimSpace(request.Query)
	matches := lookupUsers(users, query)
	slices.SortStableFunc(matches, compareUsers)

	result := UserLookupResult{
		Query:           query,
		Matches:         matches,
		VisibilityScope: visibleScopeLabel,
	}

	switch len(matches) {
	case 0:
		result.Status = targeting.StatusNotFound
	case 1:
		result.Status = targeting.StatusResolved
		result.Selected = &matches[0]
		result.Matches = nil
	default:
		result.Status = targeting.StatusAmbiguous
	}

	return result, nil
}

func filterUsers(users []User, query string) []User {
	if query == "" {
		return append([]User(nil), users...)
	}

	filtered := make([]User, 0, len(users))
	for _, user := range users {
		if userMatchesQuery(user, query) {
			filtered = append(filtered, user)
		}
	}
	return filtered
}

func lookupUsers(users []User, query string) []User {
	if query == "" {
		return nil
	}

	exact := make([]User, 0, len(users))
	for _, user := range users {
		if userMatchesExact(user, query) {
			exact = append(exact, user)
		}
	}
	if len(exact) > 0 {
		return exact
	}

	return filterUsers(users, query)
}

func userMatchesQuery(user User, query string) bool {
	needle := normalizeSearch(query)
	if needle == "" {
		return true
	}

	fields := []string{user.ID, user.Email, user.Name, user.Title, user.DisplayLabel()}
	for _, field := range fields {
		if strings.Contains(normalizeSearch(field), needle) {
			return true
		}
	}
	return false
}

func userMatchesExact(user User, query string) bool {
	needle := normalizeSearch(query)
	if needle == "" {
		return false
	}

	fields := []string{user.ID, user.Email, user.Name, user.DisplayLabel()}
	for _, field := range fields {
		if normalizeSearch(field) == needle {
			return true
		}
	}
	return false
}

func compareUsers(left, right User) int {
	if cmp := strings.Compare(normalizeSearch(left.Name), normalizeSearch(right.Name)); cmp != 0 {
		return cmp
	}
	if cmp := strings.Compare(normalizeSearch(left.Email), normalizeSearch(right.Email)); cmp != 0 {
		return cmp
	}
	return strings.Compare(left.ID, right.ID)
}

func normalizeSearch(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
