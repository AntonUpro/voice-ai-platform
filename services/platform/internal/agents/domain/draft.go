package domain

import (
	"strings"
	"unicode/utf8"
)

// Nil fields retain the stored value when editing a draft.
type Behavior struct {
	AllowInterruption                          *bool
	ResponseTimeoutSeconds, MaxDurationMinutes *int32
	ClassificationContext                      *string
}

func (b Behavior) Valid() bool {
	return (b.ResponseTimeoutSeconds == nil || (*b.ResponseTimeoutSeconds >= 1 && *b.ResponseTimeoutSeconds <= 60)) &&
		(b.MaxDurationMinutes == nil || (*b.MaxDurationMinutes >= 1 && *b.MaxDurationMinutes <= 60)) &&
		(b.ClassificationContext == nil || validText(*b.ClassificationContext, 4096))
}

func ValidDetails(title, name, description string) bool {
	return title != "" && validText(title, 256) && validText(name, 256) && validText(description, 4096)
}

func validText(value string, limit int) bool {
	return !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= limit
}

// PreviewCharacters returns zero for an invalid phrase.
func PreviewCharacters(text string) int {
	text = strings.TrimSpace(text)
	if !validText(text, 200) {
		return 0
	}
	return utf8.RuneCountInString(text)
}

func ValidPublicationComment(comment string) bool {
	return validText(comment, 4096)
}
