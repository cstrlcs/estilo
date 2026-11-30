package core

import (
	"strings"
	"unicode/utf8"
)

const (
	maxHexDigits = 6
	hexBase      = 16
)

// Unescape decodes the CSS escapes of an identifier, turning NUL and invalid UTF-8 into U+FFFD.
func Unescape(text string) string {
	if strings.IndexByte(text, '\\') < 0 && strings.IndexByte(text, 0) < 0 &&
		utf8.ValidString(text) {
		return text
	}

	var builder strings.Builder
	builder.Grow(len(text) + utf8.UTFMax)

	for index := 0; index < len(text); {
		codePoint, size := codePointAt(text, index)
		end := index + size

		if codePoint == '\\' {
			codePoint, end = decodeEscape(text, index)
		}

		builder.WriteRune(codePoint)

		index = end
	}

	return builder.String()
}

func decodeEscape(text string, start int) (rune, int) {
	index := start + 1
	if index >= len(text) {
		return utf8.RuneError, index
	}

	if !isHexDigit(text[index]) {
		codePoint, size := codePointAt(text, index)

		return codePoint, index + size
	}

	value := 0

	digitsEnd := min(index+maxHexDigits, len(text))
	for ; index < digitsEnd && isHexDigit(text[index]); index++ {
		value = value*hexBase + strings.IndexByte("0123456789abcdef", text[index]|asciiCaseBit)
	}

	end := index + whitespaceLength(text, index)

	if value == 0 || value > utf8.MaxRune || !utf8.ValidRune(rune(value)) {
		return utf8.RuneError, end
	}

	return rune(value), end
}
