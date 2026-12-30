// Package transcript defines the text constraints shared by dialogue and storage.
package transcript

import "strings"

const MaxTextBytes = 8192

func ValidText(text string) bool {
	return len(text) <= MaxTextBytes && !strings.ContainsRune(text, 0)
}
