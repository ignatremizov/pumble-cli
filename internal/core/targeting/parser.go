package targeting

import (
	"net/mail"
	"regexp"
	"strings"
)

var (
	userIDPattern    = regexp.MustCompile(`^u_[0-9]+$`)
	channelIDPattern = regexp.MustCompile(`^c_[0-9]+$`)
	opaqueHexID      = regexp.MustCompile(`^[a-f0-9]{24}$`)
	mixedAlphaNumID  = regexp.MustCompile(`^[a-z0-9]+$`)
)

// Parser identifies syntactically canonical target inputs before alias lookup.
type Parser struct{}

// ParseTarget parses canonical email, user ID, and channel ID inputs.
func (parser Parser) ParseTarget(input string) ResolutionResult {
	trimmed := strings.TrimSpace(input)
	result := ResolutionResult{
		Input:         input,
		SelectedInput: trimmed,
	}
	if trimmed == "" {
		result.Status = StatusInvalid
		return result
	}

	if isEmail(trimmed) {
		result.InputKind = "email"
		result.ResolutionSource = SourceCanonical
		result.Status = StatusResolved
		result.Selected = ResolvedTarget{
			Kind:         TargetUser,
			Email:        strings.ToLower(trimmed),
			DisplayLabel: strings.ToLower(trimmed),
		}
		return result
	}

	if isUserID(trimmed) {
		result.InputKind = "userId"
		result.ResolutionSource = SourceCanonical
		result.Status = StatusResolved
		result.Selected = ResolvedTarget{
			Kind:         TargetUser,
			UserID:       trimmed,
			DisplayLabel: trimmed,
		}
		return result
	}

	if isChannelID(trimmed) {
		result.InputKind = "channelId"
		result.ResolutionSource = SourceCanonical
		result.Status = StatusResolved
		result.Selected = ResolvedTarget{
			Kind:         TargetChannel,
			ChannelID:    trimmed,
			DisplayLabel: trimmed,
		}
		return result
	}

	result.Status = StatusNotFound
	return result
}

// ParseMessageReference builds a channel-scoped message reference from explicit inputs.
func (parser Parser) ParseMessageReference(messageID, channelID, channelName string) ResolutionResult {
	messageID = strings.TrimSpace(messageID)
	channelID = strings.TrimSpace(channelID)
	channelName = strings.TrimSpace(channelName)

	result := ResolutionResult{
		Input:     messageID,
		InputKind: "message-ref",
	}
	if messageID == "" || (channelID == "" && channelName == "") {
		result.Status = StatusInvalid
		return result
	}

	result.ResolutionSource = SourceExplicit
	result.Status = StatusResolved
	result.MessageRef = &MessageReference{
		MessageID:        messageID,
		ConversationKind: "channel",
		ChannelID:        channelID,
		ChannelName:      channelName,
	}
	return result
}

func isEmail(input string) bool {
	address, err := mail.ParseAddress(input)
	return err == nil && strings.EqualFold(address.Address, input)
}

func isUserID(input string) bool {
	return userIDPattern.MatchString(input)
}

func isChannelID(input string) bool {
	return channelIDPattern.MatchString(input) || isOpaqueChannelID(input)
}

func isOpaqueChannelID(input string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(input))
	return opaqueHexID.MatchString(trimmed) || (mixedAlphaNumID.MatchString(trimmed) && hasLetterAndDigit(trimmed))
}

func hasLetterAndDigit(input string) bool {
	hasLetter := false
	hasDigit := false
	for _, r := range input {
		switch {
		case r >= 'a' && r <= 'z':
			hasLetter = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
		if hasLetter && hasDigit {
			return true
		}
	}
	return false
}
