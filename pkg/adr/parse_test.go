package adr

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The two heading depths a real corpus uses. The first six records of the
// project this was built from nest consequences one level deeper than the rest.
const (
	shallow = `# 1. A decision

Date: 2026-08-11

## Status

Accepted

## Context and Problem Statement

Something had to be decided. It was.

## Considered Options

1. **One.** Doing it.
2. **Two.** Not doing it.

## Decision Outcome

Chosen: **option 1**.

## Consequences

### Good

- It works.

### Bad

- It costs.

### Rejected because

- **Option 2** was rejected because nothing would have happened.
`

	deep = `# 2. An early decision

Date: 2026-08-11

## Status

Accepted

## Context and Problem Statement

The first six records were written before the shape settled.

## Considered Options

1. **One.**
2. **Two.**

## Decision Outcome

Chosen: **option 1**.

### Consequences

#### Good

- It works.

#### Bad

- It costs.

#### Rejected because

- **Option 2** lost.
`
)

func TestParseReadsBothHeadingDepths(t *testing.T) {
	tests := []struct {
		name   string
		file   string
		body   string
		number int
		title  string
	}{
		{"shallow", "0001-a-decision.md", shallow, 1, "A decision"},
		{"deep", "0002-an-early-decision.md", deep, 2, "An early decision"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			record, err := Parse("adr/"+test.file, []byte(test.body))
			if err != nil {
				t.Fatalf("parsing %s: %v", test.file, err)
			}

			if record.Number != test.number {
				t.Errorf("number is %d, want %d", record.Number, test.number)
			}
			if record.Title != test.title {
				t.Errorf("title is %q, want %q", record.Title, test.title)
			}
			if record.Date != "2026-08-11" {
				t.Errorf("date is %q, want 2026-08-11", record.Date)
			}
			for _, heading := range []string{sectionOptions, sectionBad, sectionRejected} {
				if body, ok := record.Section(heading); !ok || body == "" {
					t.Errorf("section %q was not found at this depth", heading)
				}
			}
		})
	}
}

func TestStateReadsTheLeadingClaim(t *testing.T) {
	tests := []struct {
		name         string
		status       string
		state        State
		supersedes   []int
		supersededBy []int
		amends       []int
	}{
		{
			name:   "plain",
			status: "Accepted",
			state:  Accepted,
		},
		{
			name:   "proposed",
			status: "Proposed",
			state:  Proposed,
		},
		{
			name:         "partly superseded stays accepted",
			status:       "Accepted, and its read decision is superseded by [ADR-0032](0032-tarball-reads.md).",
			state:        Accepted,
			supersededBy: []int{32},
		},
		{
			name:         "wholly superseded",
			status:       "Superseded by [ADR-0024](0024-charts.md).",
			state:        Superseded,
			supersededBy: []int{24},
		},
		{
			name:       "supersedes another",
			status:     "Accepted. Supersedes the read half of [ADR-0029](0029-reading.md).",
			state:      Accepted,
			supersedes: []int{29},
		},
		{
			name:   "amends two",
			status: "Accepted. Amends [ADR-0023](0023-a.md) and [ADR-0041](0041-b.md).",
			state:  Accepted,
			amends: []int{23, 41},
		},
		{
			name:   "amended in place is not a relation",
			status: "Accepted. Amended, see [Amendments](#amendments).",
			state:  Accepted,
		},
		{
			name:   "retired",
			status: "Retired on 2026-08-13.\n\nThe feature it governed was cut.",
			state:  Retired,
		},
		{
			name:   "nothing recognisable",
			status: "Under discussion at the next meeting.",
			state:  Unknown,
		},
		{
			name:       "both directions in one status",
			status:     "Accepted. Supersedes [ADR-0002](0002-a.md). Amends [ADR-0003](0003-b.md).",
			state:      Accepted,
			supersedes: []int{2},
			amends:     []int{3},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			record, err := Parse("adr/0009-x.md", []byte("# 9. X\n\nDate: 2026-08-11\n\n## Status\n\n"+test.status+"\n"))
			if err != nil {
				t.Fatalf("parsing: %v", err)
			}

			if record.State != test.state {
				t.Errorf("state is %q, want %q", record.State, test.state)
			}
			if !reflect.DeepEqual(record.Supersedes, test.supersedes) {
				t.Errorf("supersedes is %v, want %v", record.Supersedes, test.supersedes)
			}
			if !reflect.DeepEqual(record.SupersededBy, test.supersededBy) {
				t.Errorf("superseded by is %v, want %v", record.SupersededBy, test.supersededBy)
			}
			if !reflect.DeepEqual(record.Amends, test.amends) {
				t.Errorf("amends is %v, want %v", record.Amends, test.amends)
			}
		})
	}
}

func TestAmendmentsAreTheDatedEntries(t *testing.T) {
	body := `# 3. A decision

Date: 2026-08-11

## Status

Accepted. Amended, see [Amendments](#amendments).

## Amendments

### 2026-08-11: the audience in the context statement

It said platform teams and should not have.

### 2026-08-12: a second one

Something else.
`

	record, err := Parse("adr/0003-a-decision.md", []byte(body))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}

	want := []string{
		"2026-08-11: the audience in the context statement",
		"2026-08-12: a second one",
	}
	if !reflect.DeepEqual(record.Amendments, want) {
		t.Errorf("amendments are %v, want %v", record.Amendments, want)
	}
}

func TestHeadingsInsideFencesAreNotSections(t *testing.T) {
	body := "# 5. A decision\n\nDate: 2026-08-11\n\n## Status\n\nAccepted\n\n" +
		"## Context and Problem Statement\n\nIt looks like this:\n\n```markdown\n## Considered Options\n```\n"

	record, err := Parse("adr/0005-a-decision.md", []byte(body))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	if _, ok := record.Section(sectionOptions); ok {
		t.Error("a heading quoted inside a fence was read as a section")
	}
}

func TestParseAndReplaceStatusSkipFencedHeading(t *testing.T) {
	const path = "adr/0005-a-decision.md"
	const body = "# 5. A decision\n\n## Context\n\n```markdown\n## Status\n\nProposed\n```\n\n" +
		"## Status\n\nAccepted\n\n## Consequences\n\nSome consequences.\n"

	record, err := Parse(path, []byte(body))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	if record.StatusText != "Accepted" {
		t.Fatalf("status is %q, want Accepted", record.StatusText)
	}

	updated, err := replaceSection(body, "Status", "Retired")
	if err != nil {
		t.Fatalf("replacing status: %v", err)
	}
	want := strings.Replace(body, "\nAccepted\n", "\nRetired\n", 1)
	if updated != want {
		t.Errorf("updated record is %q, want %q", updated, want)
	}
}

func TestLinkFillsInTheReverseEdges(t *testing.T) {
	first := build(t, 1, "Accepted")
	second := build(t, 2, "Accepted. Supersedes [ADR-0001](0001-one.md).")
	third := build(t, 3, "Accepted. Amends [ADR-0001](0001-one.md).")

	log := NewLog("adr", []*Record{third, first, second}, nil)

	// Declared and derived are kept apart: the record's own field stays empty
	// because its status says nothing, and the log answers who replaced it.
	if got := log.Find(1).SupersededBy; len(got) != 0 {
		t.Errorf("0001 declares %v, and its own status claims nothing", got)
	}
	if got := log.SupersededBy(log.Find(1)); !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("0001 is superseded by %v, want [2]", got)
	}
	if got := log.Find(1).AmendedBy; !reflect.DeepEqual(got, []int{3}) {
		t.Errorf("0001 is amended by %v, want [3]", got)
	}
	if log.Next() != 4 {
		t.Errorf("the next number is %d, want 4", log.Next())
	}
}

func TestGapsAreNumbersBelowTheHighest(t *testing.T) {
	log := NewLog("adr", []*Record{build(t, 1, "Accepted"), build(t, 4, "Accepted")}, nil)

	if got := log.Gaps(); !reflect.DeepEqual(got, []int{2, 3}) {
		t.Errorf("gaps are %v, want [2 3]", got)
	}
}

func build(t *testing.T, number int, status string) *Record {
	t.Helper()

	body := "# " + strconv.Itoa(number) + ". Record\n\nDate: 2026-08-11\n\n## Status\n\n" + status + "\n"
	record, err := Parse("adr/"+pad(number)+"-record.md", []byte(body))
	if err != nil {
		t.Fatalf("building record %d: %v", number, err)
	}
	return record
}
