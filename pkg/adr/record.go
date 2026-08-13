// Package adr reads, checks and writes MADR records and the index listing them.
//
// It knows nothing about where the files came from: a caller hands it bytes and
// takes bytes back, so a repository, a directory and a fixture read alike.
package adr

import (
	"fmt"
	"sort"
	"strings"
)

// State is where a record stands. Closed, because the reason a dead decision is
// Retired rather than deleted is that a reader can see it is dead, and a state
// nobody recognises cannot say that.
type State string

// The states a record may be in. Superseded means something replaced this
// decision; Retired means nothing did.
const (
	Proposed   State = "Proposed"
	Accepted   State = "Accepted"
	Superseded State = "Superseded"
	Retired    State = "Retired"
	Unknown    State = "Unknown"
)

// Record is one ADR file, normalized. Dusk re-derives nothing a plugin
// sends, so what a reader needs is a field rather than a heading.
type Record struct {
	Number int
	Slug   string
	Path   string
	Title  string
	Date   string

	State State

	// StatusText is the Status section verbatim, because the corpus states
	// partial supersession in prose that no enum can hold.
	StatusText string

	// Supersedes and SupersededBy are what this record's own status claims, and
	// only that: a check compares them against what the other record says.
	Supersedes   []int
	SupersededBy []int

	Amends []int

	// AmendedBy is derived, because nothing in the corpus declares it: the
	// amending record is the one that says so.
	AmendedBy []int

	// Amendments are the dated headings under the Amendments section, in the
	// order the file lists them.
	Amendments []string

	// Summary is the one line the index gives this record, authored there
	// rather than in the file, so the Log fills it in.
	Summary string

	// Body is the file verbatim, so an edit rewrites what was read rather than
	// something re-rendered from these fields.
	Body string

	sections []section
}

// FileName is what this record is called on disk.
func (r *Record) FileName() string { return fmt.Sprintf("%04d-%s.md", r.Number, r.Slug) }

// Loaded reports whether the record's text was read. A caller that only listed
// a directory knows a record's number and file name and nothing else, which is
// enough to allocate the next number and to keep an index row.
func (r *Record) Loaded() bool { return strings.TrimSpace(r.Body) != "" }

// Section returns the body of the first section whose heading matches title, at
// any depth. Dusk's earliest records nest consequences one level deeper.
func (r *Record) Section(title string) (string, bool) {
	for _, s := range r.sections {
		if normalizeHeading(s.title) == normalizeHeading(title) {
			return s.body, true
		}
	}
	return "", false
}

// Log is a directory of records and the index that lists them.
type Log struct {
	Directory string
	Records   []*Record
	Index     *Index
}

// NewLog assembles a log, filling in what is knowable only once the
// whole set is in hand.
func NewLog(directory string, records []*Record, index *Index) *Log {
	sort.Slice(records, func(i, j int) bool { return records[i].Number < records[j].Number })

	log := &Log{Directory: directory, Records: records, Index: index}
	log.link()
	log.summarize()
	return log
}

// Find returns the record with this number.
func (l *Log) Find(number int) *Record {
	for _, record := range l.Records {
		if record.Number == number {
			return record
		}
	}
	return nil
}

// Highest is the largest number in use, which is what the next one follows.
func (l *Log) Highest() int {
	highest := 0
	for _, record := range l.Records {
		if record.Number > highest {
			highest = record.Number
		}
	}
	return highest
}

// Next is the number a new record takes. Numbers are never reused, so it
// follows the highest rather than filling a gap.
func (l *Log) Next() int { return l.Highest() + 1 }

// SupersededBy is every record that replaced this one, whichever side said so.
// A reader wants to know it is superseded; only a check cares who stated it.
func (l *Log) SupersededBy(record *Record) []int {
	replaced := append([]int(nil), record.SupersededBy...)

	for _, other := range l.Records {
		if holds(other.Supersedes, record.Number) {
			replaced = mergeNumbers(replaced, other.Number)
		}
	}
	return replaced
}

// Untitled are records nothing can name: their text was not read and the index
// has no row for them. An index row invented from a file name lands in a file,
// so this is reported rather than guessed at.
func (l *Log) Untitled() []*Record {
	var found []*Record
	for _, record := range l.Records {
		if record.Title == "" && l.Index.Row(record.Number) == nil {
			found = append(found, record)
		}
	}
	return found
}

// Unloaded are records whose text nobody passed in.
func (l *Log) Unloaded() []*Record {
	var found []*Record
	for _, record := range l.Records {
		if !record.Loaded() {
			found = append(found, record)
		}
	}
	return found
}

// Gaps are numbers below the highest that no file claims.
func (l *Log) Gaps() []int {
	held := map[int]bool{}
	for _, record := range l.Records {
		held[record.Number] = true
	}

	var gaps []int
	for number := 1; number < l.Highest(); number++ {
		if !held[number] {
			gaps = append(gaps, number)
		}
	}
	return gaps
}

// link derives being amended, which nothing declares. Being superseded is
// deliberately not derived: a check compares the two records' own claims, and
// filling one in from the other would make them agree by construction.
func (l *Log) link() {
	for _, record := range l.Records {
		record.AmendedBy = nil
	}

	for _, record := range l.Records {
		for _, number := range record.Amends {
			if target := l.Find(number); target != nil {
				target.AmendedBy = mergeNumbers(target.AmendedBy, record.Number)
			}
		}
	}
}

func (l *Log) summarize() {
	if l.Index == nil {
		return
	}
	for _, record := range l.Records {
		if row := l.Index.Row(record.Number); row != nil {
			record.Summary = row.Summary
		}
	}
}

func mergeNumbers(existing []int, number int) []int {
	for _, held := range existing {
		if held == number {
			return existing
		}
	}
	existing = append(existing, number)
	sort.Ints(existing)
	return existing
}
