package adr

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// LiveEnv names a real decision directory to check. Nothing is written: this
// reads somebody's records and reports what the rules say about them.
const LiveEnv = "ADR_LIVE_DIRECTORY"

// TestLive checks a corpus in the wild, which is the one thing no fixture can
// prove. It is skipped without a directory, so make check never reads anybody's
// repository.
func TestLive(t *testing.T) {
	directory := os.Getenv(LiveEnv)
	if directory == "" {
		t.Skipf("set %s to a decision directory to check one", LiveEnv)
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("reading %s: %v", directory, err)
	}

	name := filepath.Base(strings.TrimRight(directory, string(filepath.Separator)))
	var records []*Record
	var index *Index

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}

		content, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			t.Fatalf("reading %s: %v", entry.Name(), err)
		}
		held := path.Join(name, entry.Name())

		if !IsRecord(entry.Name()) {
			index = ParseIndex(held, content)
			continue
		}
		record, err := Parse(held, content)
		if err != nil {
			t.Fatalf("parsing %s: %v", entry.Name(), err)
		}
		records = append(records, record)
	}

	log := NewLog(name, records, index)
	t.Logf("%d records, highest %s, next %s", len(log.Records), pad(log.Highest()), pad(log.Next()))
	t.Log(report(log))

	shapes := log.Shapes("example", "https://example.com/owner/repo/blob/main")
	edges := 0
	for _, shape := range shapes {
		for range shape.Relations {
			edges++
		}
		if shape.Ref == "" || shape.Attributes["url"] == "" {
			t.Errorf("%s would be declared with no ref or no link", shape.Name)
		}
	}
	t.Logf("%d entities to declare, %d relations between them", len(shapes), edges)

	// Regenerating an index that is already right has to be a no-op, byte for
	// byte. Anything else quietly rewrites prose somebody spent time on.
	if index == nil || !index.Found {
		return
	}
	if rendered := index.Render(log.Rows(nil)); rendered != index.Render(index.Rows) {
		t.Errorf("regenerating this index would change it:\n%s", diff(index.Render(index.Rows), rendered))
	}
}

// diff names the first line that differs, which is all a reader needs to see
// what regenerating would have done to their file.
func diff(before, after string) string {
	held, want := strings.Split(before, "\n"), strings.Split(after, "\n")

	for at := range max(len(held), len(want)) {
		one, two := at < len(held), at < len(want)
		switch {
		case one && two && held[at] == want[at]:
			continue
		case !one:
			return fmt.Sprintf("line %d added: %s", at+1, want[at])
		case !two:
			return fmt.Sprintf("line %d removed: %s", at+1, held[at])
		default:
			return fmt.Sprintf("line %d\n  was: %s\n  now: %s", at+1, held[at], want[at])
		}
	}
	return "no line differs"
}

// report is what a person reads: the findings, grouped by rule, so a systematic
// problem does not look like forty unrelated ones.
func report(log *Log) string {
	findings := log.Check()
	if len(findings) == 0 {
		return "nothing breaks the rules"
	}

	grouped := map[Rule][]string{}
	for _, finding := range findings {
		where := finding.Path
		if finding.Number > 0 {
			where = pad(finding.Number)
		}
		grouped[finding.Rule] = append(grouped[finding.Rule], where)
	}

	rules := make([]string, 0, len(grouped))
	for rule := range grouped {
		rules = append(rules, string(rule))
	}
	sort.Strings(rules)

	var out strings.Builder
	fmt.Fprintf(&out, "%d findings\n", len(findings))
	for _, rule := range rules {
		where := grouped[Rule(rule)]
		sort.Strings(where)
		fmt.Fprintf(&out, "  %-20s %2d  %s\n", rule, len(where), strings.Join(where, " "))
	}
	return out.String()
}
