package messaging

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// DirectMessageGroupRequest captures one deliberate multi-user DM request.
type DirectMessageGroupRequest struct {
	Emails  []string                 `json:"emails,omitempty"`
	UserIDs []string                 `json:"userIds,omitempty"`
	Text    string                   `json:"text"`
	Preview bool                     `json:"preview"`
	Actor   targeting.ParticipantRef `json:"actor,omitempty"`
}

// DirectMessageGroupResult is the preview/live output for one deliberate group DM action.
type DirectMessageGroupResult struct {
	Preview          bool                       `json:"preview"`
	InputKind        string                     `json:"inputKind"`
	Inputs           []string                   `json:"inputs"`
	ResolutionSource targeting.ResolutionSource `json:"resolutionSource"`
	Target           targeting.ResolvedTarget   `json:"target"`
	Text             string                     `json:"text"`
}

// RenderHuman renders one direct-message-group result.
func (result DirectMessageGroupResult) RenderHuman(w io.Writer) error {
	action := mutationActionLabel(result.Preview, "Sent")

	if _, err := fmt.Fprintf(w, "%s group direct message to:\n", action); err != nil {
		return err
	}
	for _, participant := range result.Target.Participants {
		if _, err := fmt.Fprintf(
			w,
			"- %s [userId=%s email=%s]\n",
			sanitizeHumanLine(renderParticipantLabel(participant)),
			sanitizeHumanLine(renderOptionalString(participant.UserID, "<none>")),
			sanitizeHumanLine(renderOptionalString(participant.Email, "<none>")),
		); err != nil {
			return err
		}
	}
	if err := renderMultilineField(w, "text", result.Text); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(
		w,
		"Resolution: source=%s inputKind=%s\n",
		sanitizeHumanLine(string(result.ResolutionSource)),
		sanitizeHumanLine(result.InputKind),
	); err != nil {
		return err
	}
	if result.Preview {
		_, err := fmt.Fprintln(w, "No remote mutation performed.")
		return err
	}
	return nil
}

// DirectMessageGroupRepository enriches visible participants and sends group direct messages.
type DirectMessageGroupRepository interface {
	ListUsers(ctx context.Context) ([]discovery.User, error)
	SendDirectMessageGroup(ctx context.Context, inputKind string, inputs []string, target targeting.ResolvedTarget, text string) error
}

// DirectMessageGroupService validates, shapes, and optionally sends one group DM.
type DirectMessageGroupService struct {
	Repository DirectMessageGroupRepository
}

// Send validates one homogeneous recipient set and performs the live send unless preview-only.
func (service DirectMessageGroupService) Send(ctx context.Context, request DirectMessageGroupRequest) (DirectMessageGroupResult, error) {
	inputKind, inputs, err := validateGroupInputs(request)
	if err != nil {
		return DirectMessageGroupResult{}, err
	}
	text, err := PrepareAuthoredText(request.Text, "message text is required")
	if err != nil {
		return DirectMessageGroupResult{}, err
	}

	usersByEmail, usersByID, userErr := service.visibleUsers(ctx)
	if userErr != nil {
		usersByEmail = map[string]discovery.User{}
		usersByID = map[string]discovery.User{}
	}
	participants := make([]targeting.ParticipantRef, 0, len(inputs))
	for _, input := range inputs {
		participant := participantFromInput(inputKind, input, usersByEmail, usersByID)
		if err := validateSelfRecipient(request.Actor, participant, inputKind, input); err != nil {
			return DirectMessageGroupResult{}, err
		}
		participants = append(participants, participant)
	}
	if err := validateSelfRecipientCoverage(request.Actor, participants, inputKind, request.Preview); err != nil {
		return DirectMessageGroupResult{}, err
	}

	target := targeting.ResolvedTarget{
		Kind:         targeting.TargetDMGroup,
		Participants: participants,
		DisplayLabel: renderParticipantSetLabel(participants),
	}

	result := DirectMessageGroupResult{
		Preview:          request.Preview,
		InputKind:        inputKind,
		Inputs:           append([]string(nil), inputs...),
		ResolutionSource: targeting.SourceExplicit,
		Target:           target,
		Text:             text,
	}
	if request.Preview {
		return result, nil
	}

	if service.Repository == nil {
		return DirectMessageGroupResult{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "direct-message-group repository is required")
	}
	if err := service.Repository.SendDirectMessageGroup(ctx, inputKind, inputs, target, text); err != nil {
		return DirectMessageGroupResult{}, err
	}
	return result, nil
}

func validateGroupInputs(request DirectMessageGroupRequest) (string, []string, error) {
	emails, blankEmail := normalizeNonEmpty(request.Emails, strings.ToLower)
	userIDs, blankUserID := normalizeNonEmpty(request.UserIDs, func(value string) string { return value })
	if blankEmail || blankUserID {
		return "", nil, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "direct-message-group recipients must not be blank")
	}

	switch {
	case len(emails) == 0 && len(userIDs) == 0:
		return "", nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "exactly one homogeneous direct-message-group recipient set is required"),
			map[string]any{"selectors": []string{"emails", "userIds"}},
		)
	case len(emails) > 0 && len(userIDs) > 0:
		return "", nil, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group recipients must use one identifier type")
	}

	inputKind := "email"
	inputs := emails
	if len(userIDs) > 0 {
		inputKind = "userId"
		inputs = userIDs
	}
	if len(inputs) < 2 {
		return "", nil, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "direct-message-group requires at least two recipients"),
			map[string]any{"count": len(inputs)},
		)
	}

	seen := map[string]struct{}{}
	for _, input := range inputs {
		if _, ok := seen[input]; ok {
			return "", nil, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group contains duplicate recipients"),
				map[string]any{"recipient": input, "inputKind": inputKind},
			)
		}
		seen[input] = struct{}{}

		if inputKind == "email" {
			parsed := targeting.Parser{}.ParseTarget(input)
			if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetUser || parsed.Selected.Email == "" {
				return "", nil, coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group email recipient is invalid"),
					map[string]any{"recipient": input},
				)
			}
			continue
		}

		if !isExplicitUserID(input) {
			return "", nil, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group userId recipient is invalid"),
				map[string]any{"recipient": input},
			)
		}
	}

	return inputKind, inputs, nil
}

func (service DirectMessageGroupService) visibleUsers(ctx context.Context) (map[string]discovery.User, map[string]discovery.User, error) {
	if service.Repository == nil {
		return map[string]discovery.User{}, map[string]discovery.User{}, nil
	}

	users, err := service.Repository.ListUsers(ctx)
	if err != nil {
		return nil, nil, err
	}

	usersByEmail := make(map[string]discovery.User, len(users))
	usersByID := make(map[string]discovery.User, len(users))
	for _, user := range users {
		if email := strings.ToLower(strings.TrimSpace(user.Email)); email != "" {
			usersByEmail[email] = user
		}
		if userID := strings.TrimSpace(user.ID); userID != "" {
			usersByID[userID] = user
		}
	}
	return usersByEmail, usersByID, nil
}

func participantFromInput(inputKind, input string, usersByEmail, usersByID map[string]discovery.User) targeting.ParticipantRef {
	participant := targeting.ParticipantRef{}
	switch inputKind {
	case "email":
		participant.Email = input
		if user, ok := usersByEmail[input]; ok {
			participant.UserID = strings.TrimSpace(user.ID)
			participant.DisplayName = strings.TrimSpace(user.Name)
		}
	default:
		participant.UserID = input
		if user, ok := usersByID[input]; ok {
			participant.Email = strings.TrimSpace(user.Email)
			participant.DisplayName = strings.TrimSpace(user.Name)
		}
	}
	return participant
}

func validateSelfRecipient(actor, participant targeting.ParticipantRef, inputKind, input string) error {
	actorUserID := strings.TrimSpace(actor.UserID)
	actorEmail := strings.ToLower(strings.TrimSpace(actor.Email))

	isSelf := actorUserID != "" && participant.UserID != "" && participant.UserID == actorUserID
	if !isSelf && actorEmail != "" && participant.Email != "" {
		isSelf = strings.EqualFold(participant.Email, actorEmail)
	}
	if !isSelf {
		return nil
	}

	return coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group cannot include the caller as a recipient"),
		map[string]any{"recipient": input, "inputKind": inputKind},
	)
}

func validateSelfRecipientCoverage(actor targeting.ParticipantRef, participants []targeting.ParticipantRef, inputKind string, preview bool) error {
	if strings.TrimSpace(actor.UserID) == "" && strings.TrimSpace(actor.Email) == "" {
		if preview {
			return nil
		}
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group could not verify caller identity for self-recipient protection")
	}
	if inputKind != "email" {
		return nil
	}
	if strings.TrimSpace(actor.Email) != "" {
		return nil
	}
	if strings.TrimSpace(actor.UserID) == "" {
		return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group could not verify caller identity for self-recipient protection")
	}
	for _, participant := range participants {
		if strings.TrimSpace(participant.UserID) == "" {
			return coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message-group could not verify caller identity for self-recipient protection")
		}
	}
	return nil
}

func normalizeNonEmpty(values []string, transform func(string) string) ([]string, bool) {
	normalized := make([]string, 0, len(values))
	hadBlank := false
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			hadBlank = true
			continue
		}
		normalized = append(normalized, transform(trimmed))
	}
	return normalized, hadBlank
}

func renderParticipantSetLabel(participants []targeting.ParticipantRef) string {
	labels := make([]string, 0, len(participants))
	for _, participant := range participants {
		labels = append(labels, renderParticipantLabel(participant))
	}
	slices.Sort(labels)
	return strings.Join(labels, ", ")
}

func renderParticipantLabel(participant targeting.ParticipantRef) string {
	switch {
	case strings.TrimSpace(participant.DisplayName) != "" && strings.TrimSpace(participant.Email) != "":
		return participant.DisplayName + " <" + participant.Email + ">"
	case strings.TrimSpace(participant.DisplayName) != "":
		return participant.DisplayName
	case strings.TrimSpace(participant.Email) != "":
		return participant.Email
	case strings.TrimSpace(participant.UserID) != "":
		return participant.UserID
	default:
		return "<unknown participant>"
	}
}
