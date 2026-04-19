package files

import (
	"context"
	"regexp"
	"strings"

	"github.com/ignat/pumble-cli/internal/core/discovery"
	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
	"github.com/ignat/pumble-cli/internal/core/targeting"
)

// DirectMessageUploadTargetResolver resolves alias-backed user targets before visible lookup.
type DirectMessageUploadTargetResolver interface {
	ResolveTargetInput(ctx context.Context, input string) (targeting.ResolutionResult, error)
}

// DirectMessageUploadRepository performs shared upload stages plus the inferred direct-message final-send step.
type DirectMessageUploadRepository interface {
	SharedUploadRepository
	ListUsers(ctx context.Context) ([]discovery.User, error)
	SendDirectMessageUploaded(ctx context.Context, source SessionSource, target targeting.ResolvedTarget, text string, file Reference) (targeting.MessageReference, error)
}

// DirectMessageUploadRequest captures one direct-message upload request.
type DirectMessageUploadRequest struct {
	FilePath string `json:"filePath"`
	Text     string `json:"text"`
	Email    string `json:"email,omitempty"`
	UserID   string `json:"userId,omitempty"`
	Target   string `json:"target,omitempty"`
}

// DirectMessageUploadService validates one local file, resolves the recipient, uploads the file, and sends the DM.
type DirectMessageUploadService struct {
	Repository      DirectMessageUploadRepository
	SessionResolver SessionResolutionService
	Targets         DirectMessageUploadTargetResolver
}

var explicitUploadUserIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_]*$`)

// Upload executes one direct-message upload flow.
func (service DirectMessageUploadService) Upload(ctx context.Context, request DirectMessageUploadRequest) (UploadResult, *output.SessionSource, error) {
	localFile, err := ValidateLocalInput(request.FilePath)
	if err != nil {
		return UploadResult{}, nil, err
	}
	text, err := validateUploadText(request.Text, "message text is required")
	if err != nil {
		return UploadResult{}, nil, err
	}

	source, sessionSource, err := resolveUploadSource(ctx, service.SessionResolver)
	if err != nil {
		return UploadResult{}, nil, err
	}

	target, err := service.resolveRecipient(ctx, request)
	if err != nil {
		return UploadResult{}, sessionSource, withUploadStage(err, UploadStageResolveTarget, "failed to resolve upload target")
	}
	if err := ensureUploadWorkspaceMatches(source, target.WorkspaceID, "direct-message target"); err != nil {
		return UploadResult{}, sessionSource, withUploadStage(err, UploadStageResolveTarget, "failed to resolve upload target")
	}
	if strings.TrimSpace(target.UserID) == "" {
		return UploadResult{}, sessionSource, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message upload requires a resolved userId")
	}

	file, err := executeSharedUpload(ctx, service.Repository, source, localFile)
	if err != nil {
		return UploadResult{}, sessionSource, err
	}

	messageRef, err := service.Repository.SendDirectMessageUploaded(ctx, source, target, text, file)
	if err != nil {
		return UploadResult{}, sessionSource, withUploadStage(err, UploadStageSendDirectMessage, "failed to send uploaded direct message")
	}

	return UploadResult{
		TargetKind: UploadTargetDirectMessage,
		LocalFile:  localFile,
		File:       file,
		Message:    messageRef,
	}, sessionSource, nil
}

func (service DirectMessageUploadService) resolveRecipient(ctx context.Context, request DirectMessageUploadRequest) (targeting.ResolvedTarget, error) {
	if service.Repository == nil {
		return targeting.ResolvedTarget{}, coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "direct-message upload repository is required")
	}

	email := strings.TrimSpace(request.Email)
	userID := strings.TrimSpace(request.UserID)
	target := strings.TrimSpace(request.Target)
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
	if provided != 1 {
		return targeting.ResolvedTarget{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageConfig, "provide exactly one of --email, --user-id, or --target")
	}

	if email != "" || userID != "" {
		input := email
		if userID != "" {
			input = userID
		}
		if userID != "" {
			if !isExplicitUploadUserID(input) {
				return targeting.ResolvedTarget{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid")
			}
			return targeting.ResolvedTarget{
				Kind:         targeting.TargetUser,
				UserID:       input,
				DisplayLabel: input,
			}, nil
		}
		parsed := targeting.Parser{}.ParseTarget(input)
		if parsed.Status != targeting.StatusResolved || parsed.Selected.Kind != targeting.TargetUser {
			return targeting.ResolvedTarget{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid")
		}
		if parsed.Selected.UserID != "" {
			return parsed.Selected, nil
		}
		if email != "" {
			user, err := exactVisibleUserByEmail(ctx, service.Repository, email)
			if err != nil {
				return targeting.ResolvedTarget{}, err
			}
			return targeting.ResolvedTarget{
				Kind:         targeting.TargetUser,
				WorkspaceID:  strings.TrimSpace(user.WorkspaceID),
				UserID:       strings.TrimSpace(user.ID),
				Email:        strings.TrimSpace(user.Email),
				DisplayLabel: firstNonEmpty(strings.TrimSpace(user.Name), strings.TrimSpace(user.Email), strings.TrimSpace(user.ID)),
			}, nil
		}
	}

	query := target
	if query == "" {
		query = firstNonEmpty(email, userID)
	}
	if service.Targets != nil && target != "" {
		resolution, err := service.Targets.ResolveTargetInput(ctx, target)
		if err != nil {
			return targeting.ResolvedTarget{}, err
		}
		switch resolution.Status {
		case targeting.StatusResolved:
			if resolution.Selected.Kind != targeting.TargetUser {
				return targeting.ResolvedTarget{}, coreerrors.WithDetails(
					coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message upload requires a user target"),
					map[string]any{"input": target, "resolvedKind": string(resolution.Selected.Kind)},
				)
			}
			if strings.TrimSpace(resolution.Selected.UserID) != "" {
				return resolution.Selected, nil
			}
			query = firstNonEmpty(resolution.Selected.Email, target)
		case targeting.StatusAmbiguous:
			return targeting.ResolvedTarget{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "direct-message target matched multiple visible users"),
				map[string]any{"input": target, "matches": resolution.Matches},
			)
		case targeting.StatusInvalid:
			return targeting.ResolvedTarget{}, coreerrors.WithDetails(
				coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
				map[string]any{"input": target},
			)
		}
	}

	result, err := (discovery.UserService{Repository: directMessageUploadUserRepository{repository: service.Repository}}).LookupUser(ctx, discovery.UserLookupRequest{
		Query: query,
	})
	if err != nil {
		return targeting.ResolvedTarget{}, err
	}
	switch result.Status {
	case targeting.StatusResolved:
		if result.Selected == nil {
			return targeting.ResolvedTarget{}, coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageResolution, "user lookup resolved without a selected user")
		}
		return targeting.ResolvedTarget{
			Kind:         targeting.TargetUser,
			WorkspaceID:  strings.TrimSpace(result.Selected.WorkspaceID),
			UserID:       strings.TrimSpace(result.Selected.ID),
			Email:        strings.TrimSpace(result.Selected.Email),
			DisplayLabel: firstNonEmpty(strings.TrimSpace(result.Selected.Name), strings.TrimSpace(result.Selected.Email), strings.TrimSpace(result.Selected.ID)),
		}, nil
	case targeting.StatusAmbiguous:
		return targeting.ResolvedTarget{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "direct-message target matched multiple visible users"),
			map[string]any{"input": query, "matches": result.Matches},
		)
	default:
		return targeting.ResolvedTarget{}, coreerrors.WithDetails(
			coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
			map[string]any{"input": query},
		)
	}
}

func isExplicitUploadUserID(input string) bool {
	trimmed := strings.TrimSpace(input)
	parsed := targeting.Parser{}.ParseTarget(trimmed)
	if parsed.Status == targeting.StatusResolved {
		return parsed.InputKind == "userId" && parsed.Selected.Kind == targeting.TargetUser && strings.TrimSpace(parsed.Selected.UserID) != ""
	}
	return explicitUploadUserIDPattern.MatchString(trimmed)
}

func exactVisibleUserByEmail(ctx context.Context, repository DirectMessageUploadRepository, email string) (discovery.User, error) {
	users, err := repository.ListUsers(ctx)
	if err != nil {
		return discovery.User{}, err
	}
	needle := strings.ToLower(strings.TrimSpace(email))
	for _, user := range users {
		if strings.ToLower(strings.TrimSpace(user.Email)) == needle {
			return user, nil
		}
	}
	return discovery.User{}, coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageResolution, "direct-message target is invalid"),
		map[string]any{"input": email},
	)
}

type directMessageUploadUserRepository struct {
	repository DirectMessageUploadRepository
}

func (repository directMessageUploadUserRepository) ListUsers(ctx context.Context) ([]discovery.User, error) {
	return repository.repository.ListUsers(ctx)
}
