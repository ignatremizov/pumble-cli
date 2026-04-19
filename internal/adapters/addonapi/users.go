package addonapi

import (
	"context"
	"net/http"

	"github.com/ignat/pumble-cli/internal/core/discovery"
)

type userResponse struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Email       string `json:"email"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	IsAddonBot  bool   `json:"isAddonBot"`
	IsPumbleBot bool   `json:"isPumbleBot"`
}

// ListUsers returns the full visible user list exposed by the addon API.
func (client *Client) ListUsers(ctx context.Context) ([]discovery.User, error) {
	request, err := client.NewRequest(ctx, http.MethodGet, "/listUsers", nil, nil)
	if err != nil {
		return nil, err
	}

	var response []userResponse
	if err := client.DoJSON(request, &response); err != nil {
		return nil, err
	}

	users := make([]discovery.User, 0, len(response))
	for _, rawUser := range response {
		users = append(users, discovery.User{
			ID:          rawUser.ID,
			WorkspaceID: rawUser.WorkspaceID,
			Email:       rawUser.Email,
			Name:        rawUser.Name,
			Title:       rawUser.Title,
			Role:        rawUser.Role,
			Status:      rawUser.Status,
			IsAddonBot:  rawUser.IsAddonBot,
			IsPumbleBot: rawUser.IsPumbleBot,
		})
	}
	return users, nil
}
