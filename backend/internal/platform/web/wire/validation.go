package wire

import (
	"strings"
	"unicode/utf16"
)

// CountJavaCharacters returns how long a text is in the units Java counts: UTF-16 code
// units, not bytes and not runes. A size limit written as @Size(max = 100) rejects the
// hundred-and-first code unit, so anything else would refuse different texts.
func CountJavaCharacters(text string) int {
	return len(utf16.Encode([]rune(text)))
}

// IsBlank reports what Java's @NotBlank rejects: an absent text, an empty one, or one made
// only of whitespace.
func IsBlank(text *string) bool {
	return text == nil || strings.TrimSpace(*text) == ""
}

// TooLong reports whether a text is longer than a @Size limit. An absent text is never too
// long, because @Size ignores nulls.
func TooLong(text *string, limit int) bool {
	return text != nil && CountJavaCharacters(*text) > limit
}
