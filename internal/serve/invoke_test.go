package serve

import (
	"strings"
	"testing"

	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/adr"
)

// draft is a complete record, so a test that is about something else does not
// have to restate every field the rules require.
func draft() map[string]any {
	return map[string]any{
		"title":    "Read the directory rather than clone it",
		"summary":  "One call instead of one per file",
		"context":  "Reading a file at a time costs a call per record.",
		"options":  []any{"**Keep reading a file at a time.**", "**Download the whole tree.**"},
		"chosen":   2,
		"decision": "The tree, gated on the commit having moved.",
		"good":     []any{"One call in the steady state."},
		"bad":      []any{"A one line change transfers the whole tree."},
		"rejected": []any{"**Option 1** was rejected because its founding premise is gone."},
	}
}

func with(base map[string]any, extra map[string]any) map[string]any {
	joined := map[string]any{}
	for name, value := range base {
		joined[name] = value
	}
	for name, value := range extra {
		joined[name] = value
	}
	return joined
}

func TestRenderWritesAWholeRecord(t *testing.T) {
	held := newFixture(t)
	answer, response := invoke(t, ActionRender, with(draft(), held.corpus(t)))

	if !response.GetOk() {
		t.Fatalf("render refused: %s", response.GetMessage())
	}
	if len(answer.Documents) != 2 {
		t.Fatalf("handed back %d documents, want the record and the index", len(answer.Documents))
	}

	written := answer.Documents[0]
	if written.Path != "adr/0003-read-the-directory-rather-than-clone-it.md" {
		t.Errorf("the path is %q", written.Path)
	}
	for _, wanted := range []string{
		"# 3. Read the directory rather than clone it",
		"Date: 2026-08-13",
		"## Status\n\nAccepted.",
		"Chosen: **option 2**.",
		"### Bad\n\n- A one line change transfers the whole tree.",
		"### Rejected because",
	} {
		if !strings.Contains(written.Content, wanted) {
			t.Errorf("the record does not contain %q:\n%s", wanted, written.Content)
		}
	}
}

// TestADR0010_ARecordAndItsIndexComeBackTogether holds the rule that adding a
// record updates the index in the same change. One call hands back both, so a
// caller writes them in one commit rather than remembering the second one.
func TestADR0010_ARecordAndItsIndexComeBackTogether(t *testing.T) {
	held := newFixture(t)
	answer, response := invoke(t, ActionRender, with(draft(), held.corpus(t)))

	if !response.GetOk() {
		t.Fatalf("render refused: %s", response.GetMessage())
	}

	index := answer.Documents[len(answer.Documents)-1]
	if index.Path != "adr/README.md" {
		t.Fatalf("the last document is %q, want the index", index.Path)
	}
	if !strings.Contains(index.Content, "| [0003](0003-read-the-directory-rather-than-clone-it.md) |") {
		t.Errorf("the index does not list the new record:\n%s", index.Content)
	}
	if !strings.Contains(index.Content, "| One call instead of one per file |") {
		t.Error("the summary supplied with the record did not reach its row")
	}
	if !strings.Contains(index.Content, "## Writing one") {
		t.Error("rebuilding the index took the prose with it")
	}

	// Writing both is one commit, the result validates, and it declares.
	held.apply(t, answer)

	checked, _ := invoke(t, ActionValidate, held.corpus(t))
	if len(checked.Findings) != 0 {
		t.Errorf("what render handed back does not pass its own rules: %v", checked.Findings)
	}

	declared, _ := invoke(t, ActionEntities, with(held.corpus(t), map[string]any{
		"namespace": "example", "base_url": "https://example.com/owner/repo/blob/main",
	}))
	shape := shapeOf(t, declared.Entities, "adr:example/0003")
	if shape.Title != "Read the directory rather than clone it" {
		t.Errorf("the new record declares as %q", shape.Title)
	}
	if shape.Description != "One call instead of one per file" {
		t.Errorf("its description is %q, and the index line is what it should be", shape.Description)
	}
}

// An index nobody passed cannot be rebuilt, because rebuilding it from nothing
// would delete the prose around the table.
func TestWithoutAnIndexOnlyTheRecordComesBack(t *testing.T) {
	held := newFixture(t)
	answer, _ := invoke(t, ActionRender, with(draft(), map[string]any{"records": held.records(t)}))

	if len(answer.Documents) != 1 {
		t.Fatalf("handed back %d documents, want only the record", len(answer.Documents))
	}
	if !strings.Contains(answer.Says, "Pass the index too") {
		t.Errorf("nothing said the index could have come too: %q", answer.Says)
	}
}

// TestADR0002_TheDailyPathIsOneCall holds the workflow this exists for: an
// agent lists the directory, reads one file, and writes what comes back.
func TestADR0002_TheDailyPathIsOneCall(t *testing.T) {
	held := newFixture(t)

	answer, response := invoke(t, ActionRender, with(draft(), map[string]any{
		"paths": []any{"adr/0001-store-in-sqlite.md", "adr/0002-one-file-per-note.md"},
		"index": held.index(t),
	}))
	if !response.GetOk() {
		t.Fatalf("render refused: %s", response.GetMessage())
	}

	if len(answer.Documents) != 2 {
		t.Fatalf("handed back %d documents, want the record and the index", len(answer.Documents))
	}
	if answer.Documents[0].Path != "adr/0003-read-the-directory-rather-than-clone-it.md" {
		t.Errorf("the record is %q, so the next number was not read off the file names",
			answer.Documents[0].Path)
	}

	index := answer.Documents[1].Content
	for _, wanted := range []string{
		"| [0001](0001-store-in-sqlite.md) | Store the index in SQLite | Rebuildable, so it can be thrown away |",
		"| [0003](0003-read-the-directory-rather-than-clone-it.md) |",
	} {
		if !strings.Contains(index, wanted) {
			t.Errorf("the index is missing %q:\n%s", wanted, index)
		}
	}
}

func TestAnUnreadRecordIsRefusedWhereItsTextIsNeeded(t *testing.T) {
	paths := map[string]any{"paths": []any{"adr/0001-store-in-sqlite.md"}}

	tests := []struct {
		action string
		params map[string]any
	}{
		{ActionValidate, paths},
		{ActionEntities, with(paths, map[string]any{"namespace": "example"})},
	}

	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			_, response := invoke(t, test.action, test.params)
			if response.GetOk() {
				t.Fatal("a record nobody read was judged anyway")
			}
			if !strings.Contains(response.GetMessage(), "0001") {
				t.Errorf("the refusal does not name it: %q", response.GetMessage())
			}
		})
	}
}

func TestARowNothingCanNameIsRefusedRatherThanInvented(t *testing.T) {
	held := newFixture(t)

	_, response := invoke(t, ActionReindex, map[string]any{
		"paths": []any{"adr/0001-store-in-sqlite.md", "adr/0002-one-file-per-note.md", "adr/0003-a-new-one.md"},
		"index": held.index(t),
	})

	if response.GetOk() {
		t.Fatal("a row was invented for a record nothing named")
	}
	if !strings.Contains(response.GetMessage(), "0003") {
		t.Errorf("the refusal does not name it: %q", response.GetMessage())
	}
}

// TestADR0007_MissingFieldsComeBackAsASchema holds the rule that what is
// missing is described rather than named, for the surface with nobody on it.
func TestADR0007_MissingFieldsComeBackAsASchema(t *testing.T) {
	held := newFixture(t)

	incomplete := with(draft(), held.corpus(t))
	delete(incomplete, "rejected")
	delete(incomplete, "bad")

	_, asked := invoke(t, ActionRender, incomplete)
	answer, response := invokeWith(t, ActionRender, incomplete,
		answer(t, asked.GetElicit(), Unsupported, nil))

	if response.GetOk() {
		t.Fatal("a record with no rejected options and no downsides was written")
	}
	if len(answer.Documents) != 0 {
		t.Error("something was handed back to write anyway")
	}
	if answer.Needs == nil {
		t.Fatal("nothing said what was needed")
	}

	if answer.Needs.Type != "object" {
		t.Errorf("the shape is %q, and a JSON schema object is what elicitation carries", answer.Needs.Type)
	}
	if len(answer.Needs.Required) != 2 {
		t.Fatalf("it asks for %v, want bad and rejected", answer.Needs.Required)
	}
	for _, name := range []string{"bad", "rejected"} {
		property, ok := answer.Needs.Properties[name].(map[string]any)
		if !ok {
			t.Fatalf("%s has no property description", name)
		}
		if !listed(property) || property["description"] == "" {
			t.Errorf("%s is described as %v, which nothing can render as a question", name, property)
		}
	}
	if !strings.Contains(response.GetMessage(), "nobody was attached") {
		t.Errorf("the refusal does not say why it could not ask: %q", response.GetMessage())
	}
}

func TestSupersedeHandsBackBothDocuments(t *testing.T) {
	held := newFixture(t)
	records := held.records(t)

	answer, response := invoke(t, ActionSupersede, with(draft(), map[string]any{
		"records": records,
		"index":   held.index(t),
		"record": map[string]any{
			"path":    "adr/0001-store-in-sqlite.md",
			"content": held.read(t, "adr/0001-store-in-sqlite.md"),
		},
		"scope": "its storage half",
		"note":  "Everything else about it stands.",
	}))

	if !response.GetOk() {
		t.Fatalf("supersede refused: %s", response.GetMessage())
	}
	if len(answer.Documents) != 3 {
		t.Fatalf("handed back %d documents, want both records and the index", len(answer.Documents))
	}

	successor, replaced := answer.Documents[0], answer.Documents[1]
	if !strings.Contains(successor.Content, "Supersedes [ADR-0001](0001-store-in-sqlite.md)") {
		t.Errorf("the successor does not say what it replaces:\n%s", successor.Content)
	}
	if replaced.Path != "adr/0001-store-in-sqlite.md" {
		t.Errorf("the replaced record moved to %q", replaced.Path)
	}
	if !strings.Contains(replaced.Content, "Accepted. Its storage half is superseded by [ADR-0003]") {
		t.Errorf("a scoped supersede did not leave it Accepted:\n%s", replaced.Content)
	}
	if !strings.Contains(replaced.Content, "Everything else about it stands.") {
		t.Error("the note about what still stands was dropped")
	}
	if !strings.Contains(replaced.Content, "## Considered Options") {
		t.Error("superseding rewrote more of the old record than its status")
	}
}

func TestAmendDisclosesTheCorrectionAndMarksTheStatus(t *testing.T) {
	held := newFixture(t)

	answer, response := invoke(t, ActionAmend, map[string]any{
		"record": map[string]any{
			"path":    "adr/0002-one-file-per-note.md",
			"content": held.read(t, "adr/0002-one-file-per-note.md"),
		},
		"summary": "what the note file promises, narrowed",
		"body":    "Every markdown file is transferred; the include list decides what is parsed.",
	})

	if !response.GetOk() {
		t.Fatalf("amend refused: %s", response.GetMessage())
	}

	amended := answer.Documents[0].Content
	for _, wanted := range []string{
		"Accepted. Amended, see [Amendments](#amendments).",
		"## Amendments",
		"### 2026-08-13: what the note file promises, narrowed",
		"Every markdown file is transferred",
	} {
		if !strings.Contains(amended, wanted) {
			t.Errorf("the amendment does not contain %q:\n%s", wanted, amended)
		}
	}

	// Amending twice appends rather than replacing, because the tail is the
	// record of how the document got here.
	second, _ := invoke(t, ActionAmend, map[string]any{
		"record":  map[string]any{"path": "adr/0002-one-file-per-note.md", "content": amended},
		"summary": "a second correction",
		"body":    "Something else.",
	})
	if strings.Count(second.Documents[0].Content, "### 2026-08-13:") != 2 {
		t.Errorf("the first amendment was lost:\n%s", second.Documents[0].Content)
	}
}

func TestRetireKeepsTheFileAndSaysWhatHappened(t *testing.T) {
	held := newFixture(t)

	answer, response := invoke(t, ActionRetire, map[string]any{
		"record": map[string]any{
			"path":    "adr/0001-store-in-sqlite.md",
			"content": held.read(t, "adr/0001-store-in-sqlite.md"),
		},
		"reason": "The index it governed was cut.",
	})

	if !response.GetOk() {
		t.Fatalf("retire refused: %s", response.GetMessage())
	}

	retired := answer.Documents[0].Content
	if !strings.Contains(retired, "Retired on 2026-08-13.") {
		t.Errorf("it is not dated:\n%s", retired)
	}
	if !strings.Contains(retired, "The index it governed was cut.") {
		t.Error("it does not say what happened")
	}
	if !strings.Contains(retired, "### Rejected because") {
		t.Error("retiring took the rejected options with it, which is the whole reason the file stays")
	}
}

func TestReindexAddsTheNewRowAndKeepsTheWrittenOnes(t *testing.T) {
	held := newFixture(t)

	written, _ := invoke(t, ActionRender, with(draft(), held.corpus(t)))
	held.apply(t, written)

	answer, response := invoke(t, ActionReindex, with(held.corpus(t), map[string]any{
		"summaries": map[string]any{"3": "One call instead of one per file"},
	}))
	if !response.GetOk() {
		t.Fatalf("reindex refused: %s", response.GetMessage())
	}

	index := answer.Documents[0].Content
	for _, wanted := range []string{
		"| [0001](0001-store-in-sqlite.md) | Store the index in SQLite | Rebuildable, so it can be thrown away |",
		"| [0003](0003-read-the-directory-rather-than-clone-it.md) | Read the directory rather than clone it | One call instead of one per file |",
		"## Writing one",
	} {
		if !strings.Contains(index, wanted) {
			t.Errorf("the index is missing %q:\n%s", wanted, index)
		}
	}
}

// TestADR0002_TheCallerOwnsEveryFile holds the rule that this plugin writes
// nothing. Every action is given text and hands text back, which is what lets
// it work against a repository Dusk cannot reach at all.
func TestADR0002_TheCallerOwnsEveryFile(t *testing.T) {
	held := newFixture(t)
	before := held.fingerprint(t)

	corpus := held.corpus(t)
	one := map[string]any{
		"path": "adr/0001-store-in-sqlite.md", "content": held.read(t, "adr/0001-store-in-sqlite.md"),
	}

	runs := []struct {
		action string
		params map[string]any
	}{
		{ActionValidate, corpus},
		{ActionRender, with(draft(), corpus)},
		{ActionNext, corpus},
		{ActionReindex, corpus},
		{ActionSupersede, with(draft(), with(corpus, map[string]any{"record": one}))},
		{ActionAmend, map[string]any{"record": one, "summary": "a correction", "body": "Because."}},
		{ActionRetire, map[string]any{"record": one, "reason": "It was cut."}},
		{ActionEntities, with(corpus, map[string]any{"namespace": "example"})},
	}

	for _, run := range runs {
		t.Run(run.action, func(t *testing.T) {
			answer, response := invoke(t, run.action, run.params)
			if !response.GetOk() {
				t.Fatalf("%s refused: %s", run.action, response.GetMessage())
			}
			if held.fingerprint(t) != before {
				t.Fatalf("%s changed something on disk", run.action)
			}
			if run.action != ActionValidate && run.action != ActionNext &&
				run.action != ActionEntities && len(answer.Documents) == 0 {
				t.Errorf("%s wrote nothing and handed nothing back either", run.action)
			}
		})
	}
}

func TestValidateReportsWhatTheRulesForbid(t *testing.T) {
	held := newFixture(t)
	held.write(t, "adr/0003-a-thin-one.md", strings.Replace(
		record(3, "A thin one", "Accepted"),
		"### Rejected because\n\n- **Option 2** was rejected because nothing would have happened.\n", "", 1))

	answer, response := invoke(t, ActionValidate, held.corpus(t))
	if !response.GetOk() {
		t.Fatalf("validate refused: %s", response.GetMessage())
	}

	if !reported(answer.Findings, adr.RuleRejectedMissing) {
		t.Errorf("a record with nothing rejected was not reported: %v", answer.Findings)
	}
	if !reported(answer.Findings, adr.RuleIndexRowMissing) {
		t.Errorf("a record the index does not list was not reported: %v", answer.Findings)
	}
}

// Whichever shape the numbers in use arrive in, they count the same.
func TestNextNumberFollowsTheHighest(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]any
	}{
		{name: "file names", params: map[string]any{"paths": []any{"0001-one.md", "0004-four.md"}}},
		{name: "file names one per line", params: map[string]any{"paths": "0001-one.md\n0004-four.md"}},
		{name: "numbers", params: map[string]any{"numbers": []any{1, 4}}},
		{name: "numbers one per line", params: map[string]any{"numbers": "1\n4"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			answer, response := invoke(t, ActionNext, test.params)
			if !response.GetOk() {
				t.Fatalf("next_number refused: %s", response.GetMessage())
			}

			if answer.Numbers.Next != 5 {
				t.Errorf("the next number is %d, and a gap is never filled", answer.Numbers.Next)
			}
			if len(answer.Numbers.Gaps) != 2 {
				t.Errorf("the gaps are %v, want 2 and 3", answer.Numbers.Gaps)
			}
		})
	}
}

func TestRefusingToReadANonsenseRecord(t *testing.T) {
	_, response := invoke(t, ActionValidate, map[string]any{
		"records": []any{map[string]any{"path": "adr/notes.md", "content": "# Notes"}},
	})

	if response.GetOk() {
		t.Fatal("a file with no number was read as a record")
	}
	if !strings.Contains(response.GetMessage(), "NNNN-slug.md") {
		t.Errorf("the refusal does not say what a record is named: %q", response.GetMessage())
	}
}

func TestTooMuchAtOnceIsRefused(t *testing.T) {
	oversized := make([]any, 0, MaxDocuments+1)
	for at := 0; at <= MaxDocuments; at++ {
		oversized = append(oversized, map[string]any{"path": "adr/0001-x.md", "content": ""})
	}

	_, response := invoke(t, ActionValidate, map[string]any{"records": oversized})
	if response.GetOk() {
		t.Fatal("more files than the cap were accepted")
	}
}

func reported(findings []adr.Finding, rule adr.Rule) bool {
	for _, finding := range findings {
		if finding.Rule == rule {
			return true
		}
	}
	return false
}
