package transcription

import (
	"strings"
	"unicode/utf8"
)

const maxTextBytes = 64 << 10

func Sanitize(text string) string {
	var b strings.Builder
	b.Grow(min(len(text), maxTextBytes))
	for _, r := range text {
		switch {
		case isTabOrLineBreak(r):
			r = ' '
		case isControlCharacter(r), isBidiOverrideOrIsolate(r):
			continue
		}
		wouldExceedCap := b.Len()+utf8.RuneLen(r) > maxTextBytes
		if wouldExceedCap {
			return b.String()
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isTabOrLineBreak(r rune) bool { return r == '\t' || r == '\n' || r == '\r' }

func isControlCharacter(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) }

func isBidiOverrideOrIsolate(r rune) bool {
	return (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}
