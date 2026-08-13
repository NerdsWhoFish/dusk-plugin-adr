package adr

import (
	"strings"
	"testing"
)

func TestCheckFindsWhatTheRulesForbid(t *testing.T) {
	tests := []struct {
		name string
		file string
		body string
		want Rule
	}{
		{
			name: "no rejected options",
			file: "0001-a.md",
			body: strings.Replace(shallow, "### Rejected because\n\n- **Option 2** was rejected because nothing would have happened.\n", "", 1),
			want: RuleRejectedMissing,
		},
		{
			name: "no bad consequences",
			file: "0001-a.md",
			body: strings.Replace(shallow, "### Bad\n\n- It costs.\n", "", 1),
			want: RuleBadMissing,
		},
		{
			name: "no considered options",
			file: "0001-a.md",
			body: strings.Replace(shallow, "## Considered Options\n\n1. **One.** Doing it.\n2. **Two.** Not doing it.\n", "", 1),
			want: RuleOptionsMissing,
		},
		{
			name: "no date",
			file: "0001-a.md",
			body: strings.Replace(shallow, "Date: 2026-08-11\n", "", 1),
			want: RuleDateMissing,
		},
		{
			name: "a status nothing recognises",
			file: "0001-a.md",
			body: strings.Replace(shallow, "## Status\n\nAccepted", "## Status\n\nUnder discussion", 1),
			want: RuleStatusUnknown,
		},
		{
			name: "the heading disagrees with the file name",
			file: "0002-a.md",
			body: shallow,
			want: RuleNumberMismatch,
		},
		{
			name: "it supersedes something that does not exist",
			file: "0001-a.md",
			body: strings.Replace(shallow, "## Status\n\nAccepted", "## Status\n\nAccepted. Supersedes [ADR-0099](0099-x.md).", 1),
			want: RuleSupersedeBroken,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			record, err := Parse("adr/"+test.file, []byte(test.body))
			if err != nil {
				t.Fatalf("parsing: %v", err)
			}

			log := NewLog("adr", []*Record{record}, indexFor(t, record))
			if !broken(log.Check(), test.want) {
				t.Errorf("%s was not reported. Found: %v", test.want, log.Check())
			}
		})
	}
}

func TestACleanRecordBreaksNothing(t *testing.T) {
	record, err := Parse("adr/0001-a-decision.md", []byte(shallow))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}

	log := NewLog("adr", []*Record{record}, indexFor(t, record))
	if found := log.Check(); len(found) != 0 {
		t.Errorf("a conforming record was reported: %v", found)
	}
}

func TestASupersedeOnlyOneSideStatesIsReported(t *testing.T) {
	replaced := build(t, 1, "Accepted")
	successor := build(t, 2, "Accepted. Supersedes [ADR-0001](0001-record.md).")

	log := NewLog("adr", []*Record{replaced, successor}, nil)
	if !broken(log.checkLinks(successor), RuleSupersedeOneWay) {
		t.Error("a supersede the replaced record does not acknowledge was not reported")
	}
}

func TestTheIndexIsCheckedAgainstTheFiles(t *testing.T) {
	record, err := Parse("adr/0001-a-decision.md", []byte(shallow))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}

	index := ParseIndex("adr/README.md", []byte(
		"| # | Decision | In one line |\n| --- | --- | --- |\n"+
			"| [0001](0001-wrong-name.md) | A decision | Short |\n"+
			"| [0099](0099-nothing.md) | Not a file | Short |\n"))

	found := NewLog("adr", []*Record{record}, index).Check()
	for _, want := range []Rule{RuleIndexLinkWrong, RuleIndexRowOrphan} {
		if !broken(found, want) {
			t.Errorf("%s was not reported. Found: %v", want, found)
		}
	}
}

func TestAMissingIndexRowIsReported(t *testing.T) {
	record, err := Parse("adr/0001-a-decision.md", []byte(shallow))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}

	index := ParseIndex("adr/README.md", []byte("| # | Decision | In one line |\n| --- | --- | --- |\n| [0002](0002-x.md) | X | Y |\n"))
	if !broken(NewLog("adr", []*Record{record}, index).Check(), RuleIndexRowMissing) {
		t.Error("a record the index does not list was not reported")
	}
}

func TestAGapInTheNumbersIsReported(t *testing.T) {
	log := NewLog("adr", []*Record{build(t, 1, "Accepted"), build(t, 3, "Accepted")}, nil)

	if !broken(log.Check(), RuleNumberGap) {
		t.Error("a missing number was not reported")
	}
}

func indexFor(t *testing.T, record *Record) *Index {
	t.Helper()

	rows := "| # | Decision | In one line |\n| --- | --- | --- |\n" +
		"| [" + pad(record.Number) + "](" + record.FileName() + ") | " + record.Title + " | Short |\n"
	return ParseIndex("adr/README.md", []byte(rows))
}

func broken(found []Finding, rule Rule) bool {
	for _, finding := range found {
		if finding.Rule == rule {
			return true
		}
	}
	return false
}
