package adr

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// DefaultIndexHeader is used only when a file has no table yet. An existing
// header is kept verbatim, so a repository naming its columns differently
// keeps its names.
var DefaultIndexHeader = []string{"| # | Decision | In one line |", "| --- | --- | --- |"}

var (
	tableRulePattern = regexp.MustCompile(`^\|[\s:|-]+\|$`)
	linkPattern      = regexp.MustCompile(`\[([^\]]*)\]\(([^)]*)\)`)
)

// Row is one line of the index table.
type Row struct {
	Number  int
	Link    string
	Title   string
	Summary string
}

// Index is the file that lists the records, split so only its table is
// rewritten. Everything around the table is prose somebody wrote by hand.
type Index struct {
	Path   string
	Before []string
	Header []string
	Rows   []Row
	After  []string

	// Found is false when the file has no table, so a caller can tell a fresh
	// repository from one whose index was emptied.
	Found bool
}

// Row returns the row for a number, or nil.
func (i *Index) Row(number int) *Row {
	if i == nil {
		return nil
	}
	for at := range i.Rows {
		if i.Rows[at].Number == number {
			return &i.Rows[at]
		}
	}
	return nil
}

// ParseIndex splits an index file around its table. A file with no table parses
// as one whose table is empty and whose prose is all of it.
func ParseIndex(filePath string, data []byte) *Index {
	index := &Index{Path: filePath}
	if len(data) == 0 {
		index.Header = DefaultIndexHeader
		return index
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")

	start := findTable(lines)
	if start < 0 {
		index.Before = lines
		index.Header = DefaultIndexHeader
		return index
	}

	index.Found = true
	index.Before = lines[:start]
	index.Header = []string{lines[start], lines[start+1]}

	at := start + 2
	for ; at < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[at]), "|"); at++ {
		if row, ok := parseRow(lines[at]); ok {
			index.Rows = append(index.Rows, row)
		}
	}
	index.After = lines[at:]
	return index
}

// findTable prefers the first table that already lists records, so an index
// carrying a second table of something else is not mistaken for the index.
func findTable(lines []string) int {
	first := -1

	for at := 0; at+1 < len(lines); at++ {
		head := strings.TrimSpace(lines[at])
		if !strings.HasPrefix(head, "|") || !tableRulePattern.MatchString(strings.TrimSpace(lines[at+1])) {
			continue
		}
		if first < 0 {
			first = at
		}
		if numbered(lines[at+2:]) {
			return at
		}
	}
	return first
}

func numbered(lines []string) bool {
	for _, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			return false
		}
		if _, ok := parseRow(line); ok {
			return true
		}
	}
	return false
}

func parseRow(line string) (Row, bool) {
	cells := splitCells(line)
	if len(cells) == 0 {
		return Row{}, false
	}

	row := Row{}
	if link := linkPattern.FindStringSubmatch(cells[0]); link != nil {
		row.Link = link[2]
		row.Number, _ = strconv.Atoi(strings.TrimSpace(link[1]))
	} else {
		row.Number, _ = strconv.Atoi(strings.TrimSpace(cells[0]))
	}
	if row.Number == 0 {
		return Row{}, false
	}

	if len(cells) > 1 {
		row.Title = cells[1]
	}
	if len(cells) > 2 {
		row.Summary = cells[2]
	}
	return row, true
}

func splitCells(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")

	cells := strings.Split(trimmed, "|")
	for at := range cells {
		cells[at] = strings.TrimSpace(cells[at])
	}
	return cells
}

// Render writes the index back, replacing the table and nothing else.
func (i *Index) Render(rows []Row) string {
	lines := make([]string, 0, len(i.Before)+len(i.Header)+len(rows)+len(i.After))
	lines = append(lines, i.Before...)
	lines = append(lines, i.Header...)

	for _, row := range rows {
		lines = append(lines, fmt.Sprintf("| [%04d](%s) | %s | %s |",
			row.Number, row.Link, row.Title, row.Summary))
	}
	lines = append(lines, i.After...)
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

// Rows builds the table a log should have. An existing one line summary is kept
// because it was written by hand and nothing in a record can reproduce it.
func (l *Log) Rows(summaries map[int]string) []Row {
	rows := make([]Row, 0, len(l.Records))

	for _, record := range l.Records {
		row := Row{Number: record.Number, Link: record.FileName(), Title: record.Title}

		// The decision column is editorial: a shortened restatement somebody
		// wrote, which the file's own title does not reproduce.
		if held := l.Index.Row(record.Number); held != nil {
			if held.Title != "" {
				row.Title = held.Title
			}
			row.Summary = held.Summary
		}

		if written, ok := summaries[record.Number]; ok && strings.TrimSpace(written) != "" {
			row.Summary = strings.TrimSpace(written)
		}
		if row.Summary == "" {
			row.Summary = record.Title
		}
		rows = append(rows, row)
	}

	sort.Slice(rows, func(a, b int) bool { return rows[a].Number < rows[b].Number })
	return rows
}
