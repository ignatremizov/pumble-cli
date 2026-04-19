package addonapi

import (
	"context"
	"net/http"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// SendDirectMessageGroup sends one deliberate group direct message using a homogeneous recipient set.
func (client *Client) SendDirectMessageGroup(ctx context.Context, inputKind string, inputs []string, _ targeting.ResolvedTarget, text string) error {
	body := map[string]any{
		"text": text,
	}

	switch inputKind {
	case "email":
		body["emails"] = append([]string(nil), inputs...)
	case "userId":
		body["userIds"] = append([]string(nil), inputs...)
	default:
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group recipient kind is invalid"),
			map[string]any{"inputKind": inputKind},
		)
	}

	request, err := client.NewRequest(ctx, http.MethodPost, "/dmGroup", nil, body)
	if err != nil {
		return err
	}
	return client.DoJSON(request, nil)
}
