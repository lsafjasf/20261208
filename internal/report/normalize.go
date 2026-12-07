package report

import (
	"strings"
	"unicode"
)

// fillers are spoken filler words ignored when comparing claims.
var fillers = map[string]struct{}{
	"嗯": {}, "呃": {}, "啊": {}, "那个": {}, "这个": {}, "就是": {},
}

// normalize reduces a transcript to comparable runes: punctuation, spaces,
// uncertainty markers and filler words are dropped. Chinese text has no word
// boundaries, so fillers are removed as substrings before rune filtering.
func normalize(s string) string {
	s = strings.ReplaceAll(s, "[?]", "")
	for filler := range fillers {
		s = strings.ReplaceAll(s, filler, "")
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
