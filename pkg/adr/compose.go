package adr

import (
	"fmt"
	"regexp"
	"strings"
)

// Reference is another record, named the way a status line names one.
type Reference struct {
	Number int
	File   string
}

func (r Reference) link() string { return fmt.Sprintf("[ADR-%04d](%s)", r.Number, r.File) }

// Draft is a record about to be written. Bad and Rejected are not optional: an
// ADR with no downsides has not been thought through.
type Draft struct {
	Number  int
	Title   string
	Date    string
	State   State
	Context string

	Options []string

	// Chosen is which option won, by position. Zero leaves it unstated.
	Chosen   int
	Decision string

	Good     []string
	Bad      []string
	Rejected []string

	Supersedes []Reference
	Amends     []Reference
}

var slugTrim = regexp.MustCompile(`[^a-z0-9]+`)

// maxSlug keeps a file name readable. The number is the identity, so a long
// title being cut short costs nothing.
const maxSlug = 60

// Slugify turns a title into the file name half that follows the number.
func Slugify(title string) string {
	slug := slugTrim.ReplaceAllString(strings.ToLower(title), "-")
	slug = strings.Trim(slug, "-")

	if len(slug) > maxSlug {
		slug = strings.Trim(slug[:maxSlug], "-")
	}
	if slug == "" {
		slug = "record"
	}
	return slug
}

// FileName is what a draft is called on disk.
func (d Draft) FileName() string { return fmt.Sprintf("%04d-%s.md", d.Number, Slugify(d.Title)) }

// Render writes the draft as MADR. Prose is emitted as given, never rewrapped,
// because a sentence split across lines buries the next diff.
func (d Draft) Render() string {
	var out strings.Builder

	fmt.Fprintf(&out, "# %d. %s\n\n", d.Number, d.Title)
	fmt.Fprintf(&out, "Date: %s\n\n", d.Date)

	fmt.Fprintf(&out, "## Status\n\n%s\n\n", d.status())
	fmt.Fprintf(&out, "## Context and Problem Statement\n\n%s\n\n", strings.TrimSpace(d.Context))

	out.WriteString("## Considered Options\n\n")
	for at, option := range d.Options {
		fmt.Fprintf(&out, "%d. %s\n", at+1, strings.TrimSpace(option))
	}
	out.WriteString("\n## Decision Outcome\n\n")

	if d.Chosen > 0 {
		fmt.Fprintf(&out, "Chosen: **option %d**.\n\n", d.Chosen)
	}
	fmt.Fprintf(&out, "%s\n\n", strings.TrimSpace(d.Decision))

	out.WriteString("## Consequences\n\n")
	writeList(&out, "### Good", d.Good)
	writeList(&out, "### Bad", d.Bad)
	writeList(&out, "### Rejected because", d.Rejected)

	return strings.TrimRight(out.String(), "\n") + "\n"
}

func writeList(out *strings.Builder, heading string, items []string) {
	fmt.Fprintf(out, "%s\n\n", heading)
	for _, item := range items {
		fmt.Fprintf(out, "- %s\n", strings.TrimSpace(item))
	}
	out.WriteString("\n")
}

func (d Draft) status() string {
	state := d.State
	if state == "" {
		state = Accepted
	}

	said := string(state)
	if len(d.Supersedes) > 0 {
		said += ". Supersedes " + joinLinks(d.Supersedes)
	}
	if len(d.Amends) > 0 {
		said += ". Amends " + joinLinks(d.Amends)
	}
	return said + "."
}

func joinLinks(references []Reference) string {
	links := make([]string, 0, len(references))
	for _, reference := range references {
		links = append(links, reference.link())
	}

	switch len(links) {
	case 1:
		return links[0]
	case 2:
		return links[0] + " and " + links[1]
	default:
		return strings.Join(links[:len(links)-1], ", ") + " and " + links[len(links)-1]
	}
}

// SupersededStatus is what the replaced record's status becomes. A scope keeps
// it Accepted, because the corpus supersedes half a decision more often than
// all of it.
func SupersededStatus(by Reference, scope, note string) string {
	said := fmt.Sprintf("Superseded by %s.", by.link())
	if trimmed := strings.TrimSpace(scope); trimmed != "" {
		said = fmt.Sprintf("Accepted. %s is superseded by %s.", opened(trimmed), by.link())
	}
	if strings.TrimSpace(note) != "" {
		said += "\n\n" + strings.TrimSpace(note)
	}
	return said
}

// RetiredStatus is what a record says once nothing replaced it and nothing is
// left for it to govern.
func RetiredStatus(date, reason string) string {
	return fmt.Sprintf("Retired on %s.\n\n%s", date, strings.TrimSpace(reason))
}

// ReplaceStatus rewrites the Status section and leaves the rest alone. It takes
// a body rather than a Record so two edits can be applied to one file in turn.
func ReplaceStatus(body, status string) (string, error) {
	return replaceSection(body, "Status", status)
}

// AppendAmendment adds a dated entry, creating the Amendments section when a
// record has never been amended.
func AppendAmendment(body, date, summary, text string) string {
	entry := fmt.Sprintf("### %s: %s\n\n%s\n", date, strings.TrimSpace(summary), strings.TrimSpace(text))

	if _, ok := locate(strings.Split(body, "\n"), "Amendments"); !ok {
		return strings.TrimRight(body, "\n") + "\n\n## Amendments\n\n" + entry
	}
	return appendToSection(body, "Amendments", entry)
}

// amendedNote is how the corpus marks a status so somebody who reads no further
// still learns the record was corrected.
const amendedNote = "Amended, see [Amendments](#amendments)."

// MarkAmended puts that note on the status, leaving the state it opens with
// alone. A record already carrying it is returned unchanged.
func MarkAmended(status string) string {
	if strings.Contains(status, amendedNote) {
		return status
	}

	trimmed := strings.TrimSpace(status)
	if trimmed == "" {
		return string(Accepted) + ". " + amendedNote
	}

	head, tail, split := strings.Cut(trimmed, "\n\n")
	head = strings.TrimSpace(head)
	if !strings.HasSuffix(head, ".") {
		head += "."
	}
	head += " " + amendedNote

	if !split {
		return head
	}
	return head + "\n\n" + tail
}
