package adr

import (
	"regexp"
	"strings"
)

var headingPattern = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)

type headingScanner struct {
	fenced bool
}

// scan consumes one line and returns a heading's level and title. A zero level
// means the line is a fence marker, is inside a fence, or has no heading.
func (s *headingScanner) scan(line string) (level int, title string) {
	if strings.HasPrefix(strings.TrimSpace(line), "```") {
		s.fenced = !s.fenced
		return 0, ""
	}
	if s.fenced {
		return 0, ""
	}
	if heading := headingPattern.FindStringSubmatch(line); heading != nil {
		return len(heading[1]), strings.TrimSpace(heading[2])
	}
	return 0, ""
}
