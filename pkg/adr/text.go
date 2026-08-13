package adr

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var separators = regexp.MustCompile(`[^a-zA-Z0-9]+`)

// pad is how a number is written everywhere: in a file name, in a ref, and in
// the index. Four digits, because the corpus this was built from uses four.
func pad(number int) string { return fmt.Sprintf("%04d", number) }

// logName turns a directory into a name a ref can hold, which rules out the
// slash a nested directory has.
func logName(directory string) string {
	name := strings.Trim(separators.ReplaceAllString(strings.ToLower(directory), "-"), "-")
	if name == "" {
		return "adr"
	}
	return name
}

// firstSentence is the description fallback when the index has no line for a
// record. It stops at the first sentence break rather than at a line break.
func firstSentence(text string) string {
	trimmed := strings.TrimSpace(text)
	for at, r := range trimmed {
		if r != '.' && r != '?' && r != '!' {
			continue
		}
		if at+1 >= len(trimmed) || trimmed[at+1] == ' ' || trimmed[at+1] == '\n' {
			return strings.TrimSpace(trimmed[:at+1])
		}
	}
	return trimmed
}

// opened capitalises a phrase that is about to start a sentence, leaving a
// markdown link or a code span alone.
func opened(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 || !unicode.IsLetter(first) {
		return text
	}
	return string(unicode.ToUpper(first)) + text[size:]
}

func plural(count int, thing string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, thing)
	}
	return fmt.Sprintf("%d %ss", count, thing)
}
