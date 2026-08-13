package adr

import (
	"strings"
	"testing"
)

const indexFile = `# Architecture Decision Records

Decisions are recorded as MADR records.

**The value is the rejected alternatives**, not the decision itself.

## Index

| # | Decision | In one line |
| --- | --- | --- |
| [0001](0001-one.md) | The first decision | Something short and hand written |
| [0002](0002-two.md) | The second decision | Another line somebody wrote by hand |

## Writing one

Number sequentially and never reuse a number.
`

func TestIndexParsesRowsAndKeepsTheProseAroundThem(t *testing.T) {
	index := ParseIndex("adr/README.md", []byte(indexFile))

	if !index.Found {
		t.Fatal("the table was not found")
	}
	if len(index.Rows) != 2 {
		t.Fatalf("read %d rows, want 2", len(index.Rows))
	}

	first := index.Rows[0]
	if first.Number != 1 || first.Link != "0001-one.md" || first.Title != "The first decision" {
		t.Errorf("the first row read as %+v", first)
	}
	if first.Summary != "Something short and hand written" {
		t.Errorf("the summary read as %q", first.Summary)
	}
}

// TestADR0005_IndexProseSurvivesRegeneration holds the rule that only the table
// is rewritten. The file around it is prose somebody wrote and nothing else
// reproduces.
func TestADR0005_IndexProseSurvivesRegeneration(t *testing.T) {
	index := ParseIndex("adr/README.md", []byte(indexFile))
	rendered := index.Render(index.Rows)

	for _, kept := range []string{
		"# Architecture Decision Records",
		"**The value is the rejected alternatives**, not the decision itself.",
		"## Writing one",
		"Number sequentially and never reuse a number.",
	} {
		if !strings.Contains(rendered, kept) {
			t.Errorf("regenerating dropped %q", kept)
		}
	}
	if rendered != indexFile {
		t.Errorf("a table that did not change should round trip byte for byte, got:\n%s", rendered)
	}
}

func TestRowsKeepAnExistingSummaryAndTakeAGivenOne(t *testing.T) {
	first := build(t, 1, "Accepted")
	second := build(t, 2, "Accepted")
	third := build(t, 3, "Accepted")

	log := NewLog("adr", []*Record{first, second, third}, ParseIndex("adr/README.md", []byte(indexFile)))
	rows := log.Rows(map[int]string{3: "The one just written"})

	if len(rows) != 3 {
		t.Fatalf("built %d rows, want 3", len(rows))
	}
	if rows[0].Summary != "Something short and hand written" {
		t.Errorf("an existing summary was lost: %q", rows[0].Summary)
	}
	if rows[2].Summary != "The one just written" {
		t.Errorf("the given summary was not used: %q", rows[2].Summary)
	}
	if rows[2].Link != "0003-record.md" {
		t.Errorf("the new row links %q", rows[2].Link)
	}
}

func TestAnIndexWithNoTableStillRenders(t *testing.T) {
	index := ParseIndex("adr/README.md", nil)
	if index.Found {
		t.Fatal("an empty file has no table to find")
	}

	rendered := index.Render([]Row{{Number: 1, Link: "0001-one.md", Title: "One", Summary: "Short"}})
	want := strings.Join(DefaultIndexHeader, "\n") + "\n| [0001](0001-one.md) | One | Short |\n"

	if rendered != want {
		t.Errorf("rendered:\n%s\nwant:\n%s", rendered, want)
	}
}

func TestTheIndexIsTheTableThatListsRecords(t *testing.T) {
	withTwoTables := `# Decisions

| Column | Meaning |
| --- | --- |
| Number | What it is called |

## Index

| # | Decision | In one line |
| --- | --- | --- |
| [0001](0001-one.md) | The first decision | Short |
`

	index := ParseIndex("adr/README.md", []byte(withTwoTables))
	if len(index.Rows) != 1 || index.Rows[0].Number != 1 {
		t.Fatalf("the wrong table was taken for the index: %+v", index.Rows)
	}
	if !strings.Contains(strings.Join(index.Before, "\n"), "| Number | What it is called |") {
		t.Error("the legend table was consumed rather than kept")
	}
}
