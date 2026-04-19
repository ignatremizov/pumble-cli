package addonapi

import (
	"context"
	"net/http"
	"strings"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// SendDirectMessage sends one direct message to one resolved user by canonical user ID or email.
func (client *Client) SendDirectMessage(ctx context.Context, target targeting.ResolvedTarget, text string) error {
	body := map[string]any{
		"text": text,
	}

	switch {
	case strings.TrimSpace(target.UserID) != "":
		body["userId"] = strings.TrimSpace(target.UserID)
	case strings.TrimSpace(target.Email) != "":
		body["email"] = strings.TrimSpace(target.Email)
	default:
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is missing a canonical recipient")
	}

	request, err := client.NewRequest(ctx, http.MethodPost, "/dmUser", nil, body)
	if err != nil {
		return err
	}
	return client.DoJSON(request, nil)
}
