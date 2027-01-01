package domain

import (
	"strings"
	"unicode/utf8"
)

const MaxPublicationComment = 4096

func ValidPublicationComment(comment string) bool {
	return !strings.ContainsRune(comment, 0) && utf8.RuneCountInString(comment) <= MaxPublicationComment
}
