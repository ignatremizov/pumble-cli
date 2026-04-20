package messaging

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// DirectMessageTargetInputResolver resolves canonical or alias-backed target inputs before visible-user lookup.
type DirectMessageTargetInputResolver interface {
	ResolveTargetInput(ctx context.Context, input string) (targeting.ResolutionResult, error)
}

// DirectMessageSelector identifies one direct-message recipient by explicit input.
type DirectMessageSelector struct {
	Email  string `json:"email,omitempty"`
	UserID string `json:"userId,omitempty"`
	Target string `json:"target,omitempty"`
}

// Validate reports whether exactly one direct-message selector was provided.
func (selector DirectMessageSelector) Validate() error {
	email := strings.TrimSpace(selector.Email)
	userID := strings.TrimSpace(selector.UserID)
	target := strings.TrimSpace(selector.Target)

	provided := 0
	if email != "" {
		provided++
	}
	if userID != "" {
		provided++
	}
	if target != "" {
		provided++
	}

	switch provided {
	case 0:
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one direct-message selector is required"),
			map[string]any{"selectors": []string{"email", "userId", "target"}},
		)
	case 1:
		if email != "" {
			parsed := targeting.Parser{}.ParseTarget(email)
			if parsed.Status != targeting.StatusResolved || parsed.InputKind != "email" || parsed.Selected.Kind != targeting.TargetUser {
				return coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
					map[string]any{"input": email, "inputKind": "email"},
				)
			}
		}
		if userID != "" && !isExplicitUserID(userID) {
			return coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
				map[string]any{"input": userID, "inputKind": "userId"},
			)
		}
		return nil
	default:
		return coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide only one of --email, --user-id, or --target"),
			map[string]any{
				"email":  email,
				"userId": userID,
				"target": target,
			},
		)
	}
}

func (selector DirectMessageSelector) input() (string, string) {
	if email := strings.TrimSpace(selector.Email); email != "" {
		return email, "email"
	}
	if userID := strings.TrimSpace(selector.UserID); userID != "" {
		return userID, "userId"
	}
	return strings.TrimSpace(selector.Target), "target"
}

// DirectMessageRequest captures one one-to-one direct-message request.
type DirectMessageRequest struct {
	Recipient DirectMessageSelector `json:"recipient"`
	Text      string                `json:"text"`
	Preview   bool                  `json:"preview"`
}

// DirectMessageResult is the preview/live output for one one-to-one DM action.
type DirectMessageResult struct {
	Preview    bool                       `json:"preview"`
	Resolution targeting.ResolutionResult `json:"resolution"`
	Target     targeting.ResolvedTarget   `json:"target"`
	Text       string                     `json:"text"`
}

// RenderHuman renders one direct-message result.
func (result DirectMessageResult) RenderHuman(w io.Writer) error {
	action := mutationActionLabel(result.Preview, "Sent")

	if _, err := fmt.Fprintf(
		w,
		"%s direct message to %s [userId=%s email=%s]\n",
		action,
		sanitizeHumanLine(renderResolvedTargetLabel(result.Target)),
		sanitizeHumanLine(renderOptionalString(result.Target.UserID, "<none>")),
		sanitizeHumanLine(renderOptionalString(result.Target.Email, "<none>")),
	); err != nil {
		return err
	}
	if err := renderMultilineField(w, "text", result.Text); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(
		w,
		"Resolution: source=%s input=%q\n",
		sanitizeHumanLine(string(result.Resolution.ResolutionSource)),
		sanitizeHumanLine(result.Resolution.Input),
	); err != nil {
		return err
	}
	if result.Preview {
		_, err := fmt.Fprintln(w, "No remote mutation performed.")
		return err
	}
	return nil
}

// DirectMessageRepository resolves visible users and sends one-to-one direct messages.
type DirectMessageRepository interface {
	ListUsers(ctx context.Context) ([]discovery.User, error)
	SendDirectMessage(ctx context.Context, target targeting.ResolvedTarget, text string) error
}

// DirectMessageService resolves and optionally sends one one-to-one direct message.
type DirectMessageService struct {
	Repository DirectMessageRepository
	Targets    DirectMessageTargetInputResolver
}

// Send resolves one intended recipient and performs the live send unless preview-only.
func (service DirectMessageService) Send(ctx context.Context, request DirectMessageRequest) (DirectMessageResult, error) {
	if err := request.Recipient.Validate(); err != nil {
		return DirectMessageResult{}, err
	}

	text, err := PrepareAuthoredText(request.Text, "message text is required")
	if err != nil {
		return DirectMessageResult{}, err
	}

	resolution, err := service.resolveRecipient(ctx, request.Recipient)
	if err != nil {
		return DirectMessageResult{}, err
	}

	result := DirectMessageResult{
		Preview:    request.Preview,
		Resolution: resolution,
		Target:     resolution.Selected,
		Text:       text,
	}
	if request.Preview {
		return result, nil
	}

	if service.Repository == nil {
		return DirectMessageResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "direct-message repository is required")
	}
	if err := service.Repository.SendDirectMessage(ctx, resolution.Selected, text); err != nil {
		return DirectMessageResult{}, err
	}
	return result, nil
}

func (service DirectMessageService) resolveRecipient(ctx context.Context, selector DirectMessageSelector) (targeting.ResolutionResult, error) {
	input, inputKind := selector.input()
	if inputKind != "target" {
		if inputKind == "userId" {
			if !isExplicitUserID(input) {
				return targeting.ResolutionResult{}, coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
					map[string]any{"input": input, "inputKind": inputKind},
				)
			}
			return service.enrichExplicitRecipient(ctx, targeting.ResolutionResult{
				Input:            input,
				InputKind:        inputKind,
				SelectedInput:    input,
				ResolutionSource: targeting.SourceExplicit,
				Status:           targeting.StatusResolved,
				Selected: targeting.ResolvedTarget{
					Kind:         targeting.TargetUser,
					UserID:       input,
					DisplayLabel: input,
				},
			})
		}

		parsed := targeting.Parser{}.ParseTarget(input)
		if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetUser {
			return targeting.ResolutionResult{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
				map[string]any{"input": input, "inputKind": inputKind},
			)
		}
		if parsed.InputKind == "" {
			parsed.InputKind = inputKind
		}
		return service.enrichExplicitRecipient(ctx, parsed)
	}

	parsed := targeting.Parser{}.ParseTarget(input)
	if parsed.Status == targeting.StatusResolved {
		if parsed.Selected.Kind != targeting.TargetUser {
			return targeting.ResolutionResult{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target must resolve to a user"),
				map[string]any{
					"input": input,
					"kind":  string(parsed.Selected.Kind),
				},
			)
		}
		return service.enrichExplicitRecipient(ctx, parsed)
	}
	if isCanonicalTargetUserID(input) {
		return service.enrichExplicitRecipient(ctx, targeting.ResolutionResult{
			Input:            input,
			InputKind:        "userId",
			SelectedInput:    strings.TrimSpace(input),
			ResolutionSource: targeting.SourceCanonical,
			Status:           targeting.StatusResolved,
			Selected: targeting.ResolvedTarget{
				Kind:         targeting.TargetUser,
				UserID:       strings.TrimSpace(input),
				DisplayLabel: strings.TrimSpace(input),
			},
		})
	}

	if service.Targets != nil {
		resolution, err := service.Targets.ResolveTargetInput(ctx, input)
		if err != nil {
			return targeting.ResolutionResult{}, err
		}

		switch resolution.Status {
		case targeting.StatusResolved:
			if resolution.Selected.Kind != targeting.TargetUser {
				return targeting.ResolutionResult{}, coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target must resolve to a user"),
					map[string]any{
						"input": input,
						"kind":  string(resolution.Selected.Kind),
					},
				)
			}
			resolution.InputKind = "target"
			return service.revalidateAliasResolvedRecipient(ctx, input, resolution)
		case targeting.StatusAmbiguous:
			return targeting.ResolutionResult{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "direct-message target matched multiple aliases"),
				map[string]any{
					"input":   input,
					"matches": resolution.Matches,
				},
			)
		case targeting.StatusInvalid:
			return targeting.ResolutionResult{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
				map[string]any{"input": input},
			)
		}
	}

	if service.Repository == nil {
		return targeting.ResolutionResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "direct-message repository is required")
	}

	users, err := service.Repository.ListUsers(ctx)
	if err != nil {
		return targeting.ResolutionResult{}, err
	}

	result, err := discovery.UserService{
		Repository: dmUserRepository{users: users},
	}.LookupUser(ctx, discovery.UserLookupRequest{Query: input})
	if err != nil {
		return targeting.ResolutionResult{}, err
	}

	switch result.Status {
	case targeting.StatusResolved:
		selected := resolvedTargetFromUser(*result.Selected)
		return targeting.ResolutionResult{
			Input:            input,
			InputKind:        "target",
			SelectedInput:    firstNonEmpty(selected.UserID, selected.Email, input),
			ResolutionSource: targeting.SourceLookup,
			Status:           targeting.StatusResolved,
			Selected:         selected,
		}, nil
	case targeting.StatusAmbiguous:
		matches := make([]targeting.ResolvedTarget, 0, len(result.Matches))
		for _, match := range result.Matches {
			matches = append(matches, resolvedTargetFromUser(match))
		}
		return targeting.ResolutionResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "direct-message target matched multiple visible users"),
			map[string]any{
				"input":   input,
				"matches": matches,
			},
		)
	default:
		return targeting.ResolutionResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target did not match a visible user"),
			map[string]any{"input": input},
		)
	}
}

func (service DirectMessageService) revalidateAliasResolvedRecipient(
	ctx context.Context,
	input string,
	resolution targeting.ResolutionResult,
) (targeting.ResolutionResult, error) {
	if service.Repository == nil {
		return resolution, nil
	}
	var users []discovery.User
	if listedUsers, err := service.Repository.ListUsers(ctx); err == nil {
		users = listedUsers
	} else {
		return targeting.ResolutionResult{}, coreerrors.Wrap(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "failed to refresh alias-resolved direct-message target", err)
	}
	var userByID *discovery.User
	var userByEmail *discovery.User
	for index := range users {
		user := users[index]
		if strings.TrimSpace(resolution.Selected.UserID) != "" && strings.TrimSpace(user.ID) == strings.TrimSpace(resolution.Selected.UserID) {
			userByID = &user
		}
		if strings.TrimSpace(resolution.Selected.Email) != "" && strings.EqualFold(strings.TrimSpace(user.Email), strings.TrimSpace(resolution.Selected.Email)) {
			userByEmail = &user
		}
	}
	switch {
	case userByID != nil && userByEmail != nil && strings.TrimSpace(userByID.ID) != strings.TrimSpace(userByEmail.ID):
		return targeting.ResolutionResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
			map[string]any{"input": input},
		)
	case userByID != nil:
		resolution.Selected = resolvedTargetFromUser(*userByID)
		resolution.SelectedInput = firstNonEmpty(resolution.Selected.UserID, resolution.Selected.Email, strings.TrimSpace(input))
		return resolution, nil
	case userByEmail != nil:
		resolution.Selected = resolvedTargetFromUser(*userByEmail)
		resolution.SelectedInput = firstNonEmpty(resolution.Selected.UserID, resolution.Selected.Email, strings.TrimSpace(input))
		return resolution, nil
	default:
		return targeting.ResolutionResult{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target did not match a visible user"),
			map[string]any{"input": input},
		)
	}
}

func (service DirectMessageService) enrichExplicitRecipient(ctx context.Context, resolution targeting.ResolutionResult) (targeting.ResolutionResult, error) {
	if service.Repository == nil || resolution.Status != targeting.StatusResolved || resolution.Selected.Kind != targeting.TargetUser {
		return resolution, nil
	}
	users, listErr := service.Repository.ListUsers(ctx)
	if listErr == nil {
		for _, user := range users {
			switch {
			case resolution.Selected.UserID != "" && strings.TrimSpace(user.ID) == resolution.Selected.UserID:
				resolution.Selected.UserID = strings.TrimSpace(user.ID)
				resolution.Selected.Email = firstNonEmpty(resolution.Selected.Email, strings.TrimSpace(user.Email))
				resolution.Selected.DisplayLabel = firstNonEmpty(strings.TrimSpace(user.Name), strings.TrimSpace(user.Email), resolution.Selected.UserID)
				return resolution, nil
			case resolution.Selected.Email != "" && strings.EqualFold(strings.TrimSpace(user.Email), resolution.Selected.Email):
				resolution.Selected.UserID = firstNonEmpty(resolution.Selected.UserID, strings.TrimSpace(user.ID))
				resolution.Selected.Email = strings.TrimSpace(user.Email)
				resolution.Selected.DisplayLabel = firstNonEmpty(strings.TrimSpace(user.Name), strings.TrimSpace(user.Email), resolution.Selected.UserID)
				return resolution, nil
			}
		}
	}
	return resolution, nil
}

func isExplicitUserID(input string) bool {
	trimmed := strings.TrimSpace(input)
	parsed := targeting.Parser{}.ParseTarget(trimmed)
	return parsed.Status == targeting.StatusResolved &&
		parsed.InputKind == "userId" &&
		parsed.Selected.Kind == targeting.TargetUser &&
		strings.TrimSpace(parsed.Selected.UserID) != ""
}

func isCanonicalTargetUserID(input string) bool {
	trimmed := strings.TrimSpace(input)
	return strings.Contains(trimmed, "_") && isExplicitUserID(trimmed) && !strings.HasPrefix(trimmed, "c_")
}

type dmUserRepository struct {
	users []discovery.User
}

func (repository dmUserRepository) ListUsers(context.Context) ([]discovery.User, error) {
	return repository.users, nil
}

func resolvedTargetFromUser(user discovery.User) targeting.ResolvedTarget {
	return targeting.ResolvedTarget{
		Kind:         targeting.TargetUser,
		UserID:       strings.TrimSpace(user.ID),
		Email:        strings.TrimSpace(user.Email),
		DisplayLabel: user.DisplayLabel(),
	}
}

func renderResolvedTargetLabel(target targeting.ResolvedTarget) string {
	if label := strings.TrimSpace(target.DisplayLabel); label != "" {
		return label
	}
	return firstNonEmpty(target.Email, target.UserID, target.ConversationID, "<unknown target>")
}
