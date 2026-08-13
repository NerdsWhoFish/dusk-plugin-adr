package adr

import (
	"fmt"
	"strings"
)

// bounds locate one section in a file: the heading line, where its body starts,
// and where the next heading at its level or shallower begins.
type bounds struct {
	heading int
	start   int
	end     int
	level   int
}

// locate finds a section by heading text at any depth. Fences are tracked
// because a hash inside a code block is not a heading.
func locate(lines []string, title string) (bounds, bool) {
	want := normalizeHeading(title)
	found := bounds{heading: -1}
	fenced := false

	for at, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}

		heading := headingPattern.FindStringSubmatch(line)
		if heading == nil {
			continue
		}
		level := len(heading[1])

		if found.heading >= 0 {
			if level <= found.level {
				found.end = at
				return found, true
			}
			continue
		}
		if normalizeHeading(heading[2]) == want {
			found = bounds{heading: at, start: at + 1, end: len(lines), level: level}
		}
	}

	if found.heading < 0 {
		return bounds{}, false
	}
	return found, true
}

// replaceSection rewrites one section's body, leaving every other byte of the
// file where it was.
func replaceSection(body, title, replacement string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	at, ok := locate(lines, title)
	if !ok {
		return "", fmt.Errorf("adr: this record has no %s section to rewrite", title)
	}

	rebuilt := make([]string, 0, len(lines))
	rebuilt = append(rebuilt, lines[:at.start]...)
	rebuilt = append(rebuilt, "", strings.TrimSpace(replacement), "")
	rebuilt = append(rebuilt, lines[at.end:]...)
	return strings.Join(rebuilt, "\n"), nil
}

// appendToSection puts an entry at the end of a section, which is where a dated
// amendment goes so the newest is last.
func appendToSection(body, title, entry string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	at, ok := locate(lines, title)
	if !ok {
		return strings.TrimRight(body, "\n") + "\n\n" + strings.TrimSpace(entry) + "\n"
	}

	held := strings.TrimRight(strings.Join(lines[at.start:at.end], "\n"), "\n")

	rebuilt := make([]string, 0, len(lines))
	rebuilt = append(rebuilt, lines[:at.start]...)
	rebuilt = append(rebuilt, held, "", strings.TrimSpace(entry), "")
	rebuilt = append(rebuilt, lines[at.end:]...)
	return strings.Join(rebuilt, "\n")
}
