package adr

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	fileNamePattern = regexp.MustCompile(`^(\d+)-(.+)\.md$`)
	headingPattern  = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	titlePattern    = regexp.MustCompile(`^(\d+)\.\s+(.*)$`)
	datePattern     = regexp.MustCompile(`(?m)^Date:\s*(.+?)\s*$`)
	referencePattern = regexp.MustCompile(`(?i)ADR[- ]0*(\d+)`)
	amendedPattern  = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})`)
)

// Longest first: Go's regexp alternation is leftmost-first, so "supersedes"
// would otherwise win inside "superseded by" and reverse the direction.
var verbPattern = regexp.MustCompile(`(?i)\b(superseded by|supersedes|supersede|amended by|amends|amend)\b`)

type section struct {
	level int
	title string
	body  string
}

// IsRecord reports whether a file name looks like a numbered record. The index
// lives in the same directory and is not one.
func IsRecord(name string) bool { return fileNamePattern.MatchString(path.Base(name)) }

// NumberOf reads the number a file name claims, which is the only place a
// record's identity is fixed.
func NumberOf(name string) (int, error) {
	parts := fileNamePattern.FindStringSubmatch(path.Base(name))
	if parts == nil {
		return 0, fmt.Errorf("adr: %q is not named NNNN-slug.md", name)
	}
	return strconv.Atoi(parts[1])
}

// Parse reads one record. The number and slug come from the file name, because
// that is the identity the index links to and a heading can disagree with it.
func Parse(filePath string, data []byte) (*Record, error) {
	name := path.Base(filePath)

	parts := fileNamePattern.FindStringSubmatch(name)
	if parts == nil {
		return nil, fmt.Errorf("adr: %q is not named NNNN-slug.md", name)
	}

	number, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, fmt.Errorf("adr: %q: %w", name, err)
	}

	body := string(data)
	record := &Record{
		Number:   number,
		Slug:     parts[2],
		Path:     filePath,
		Body:     body,
		sections: split(body),
	}

	record.Title = title(record)
	record.Date = date(body)
	record.readStatus()
	record.readAmendments()
	return record, nil
}

// split walks the file into sections. Fences are tracked because a hash inside
// a code block is not a heading, and ADRs quote markdown.
func split(body string) []section {
	var (
		found   []section
		current *section
		lines   []string
		fenced  bool
	)

	flush := func() {
		if current != nil {
			current.body = strings.TrimSpace(strings.Join(lines, "\n"))
			found = append(found, *current)
		}
		lines = nil
	}

	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}

		if heading := headingPattern.FindStringSubmatch(line); heading != nil && !fenced {
			flush()
			current = &section{level: len(heading[1]), title: strings.TrimSpace(heading[2])}
			continue
		}
		lines = append(lines, line)
	}
	flush()
	return found
}

func title(record *Record) string {
	for _, s := range record.sections {
		if s.level != 1 {
			continue
		}
		if parts := titlePattern.FindStringSubmatch(s.title); parts != nil {
			return strings.TrimSpace(parts[2])
		}
		return s.title
	}
	return ""
}

// HeadingNumber is the number the title claims, or zero. It is read separately
// from the file name so a check can report the two disagreeing.
func (r *Record) HeadingNumber() int {
	for _, s := range r.sections {
		if s.level != 1 {
			continue
		}
		if parts := titlePattern.FindStringSubmatch(s.title); parts != nil {
			number, err := strconv.Atoi(parts[1])
			if err == nil {
				return number
			}
		}
		return 0
	}
	return 0
}

func date(body string) string {
	if parts := datePattern.FindStringSubmatch(body); parts != nil {
		return strings.TrimSpace(parts[1])
	}
	return ""
}

func (r *Record) readStatus() {
	text, _ := r.Section("Status")
	r.StatusText = text
	r.State = stateOf(text)
	r.Supersedes, r.SupersededBy, r.Amends = references(text)
}

// stateOf reads the leading claim rather than scanning the whole section. A
// record that is partly superseded opens with Accepted and stays Accepted.
func stateOf(status string) State {
	lower := strings.ToLower(strings.TrimSpace(status))
	if lower == "" {
		return Unknown
	}

	for _, state := range []State{Retired, Superseded, Proposed, Accepted} {
		if strings.HasPrefix(lower, strings.ToLower(string(state))) {
			return state
		}
	}

	switch {
	case strings.Contains(lower, "retired"):
		return Retired
	case strings.Contains(lower, "proposed"):
		return Proposed
	case strings.Contains(lower, "accepted"):
		return Accepted
	}
	return Unknown
}

// references reads the relations a status states. Each verb owns the text up to
// the next verb, which is what keeps "supersedes A. Amends B" from merging.
func references(status string) (supersedes, supersededBy, amends []int) {
	verbs := verbPattern.FindAllStringSubmatchIndex(status, -1)

	for i, verb := range verbs {
		end := len(status)
		if i+1 < len(verbs) {
			end = verbs[i+1][0]
		}

		found := numbersIn(status[verb[1]:end])
		switch strings.ToLower(status[verb[2]:verb[3]]) {
		case "superseded by":
			supersededBy = append(supersededBy, found...)
		case "supersedes", "supersede":
			supersedes = append(supersedes, found...)
		case "amended by":
			// Recorded on the amending record, so this direction is derived.
		default:
			amends = append(amends, found...)
		}
	}
	return unique(supersedes), unique(supersededBy), unique(amends)
}

func numbersIn(text string) []int {
	var found []int
	for _, match := range referencePattern.FindAllStringSubmatch(text, -1) {
		if number, err := strconv.Atoi(match[1]); err == nil {
			found = append(found, number)
		}
	}
	return found
}

func unique(numbers []int) []int {
	if len(numbers) == 0 {
		return nil
	}

	seen := map[int]bool{}
	var kept []int
	for _, number := range numbers {
		if !seen[number] {
			seen[number] = true
			kept = append(kept, number)
		}
	}
	sort.Ints(kept)
	return kept
}

// readAmendments collects the dated entries under the Amendments section, which
// are the headings deeper than it and before the next one at its level.
func (r *Record) readAmendments() {
	r.Amendments = nil

	start := -1
	depth := 0
	for i, s := range r.sections {
		if normalizeHeading(s.title) == "amendments" {
			start, depth = i, s.level
			break
		}
	}
	if start < 0 {
		return
	}

	for _, s := range r.sections[start+1:] {
		if s.level <= depth {
			break
		}
		if amendedPattern.MatchString(s.title) {
			r.Amendments = append(r.Amendments, s.title)
		}
	}
}

func normalizeHeading(title string) string {
	trimmed := strings.TrimSpace(strings.ToLower(title))
	trimmed = strings.Trim(trimmed, "*_`")
	return strings.TrimSuffix(trimmed, ":")
}
