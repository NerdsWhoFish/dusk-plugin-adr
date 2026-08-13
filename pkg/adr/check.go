package adr

import (
	"fmt"
	"sort"
	"strings"
)

// Rule names one thing a record or a log may get wrong. Stable, because it is
// what a caller filters and suppresses by.
type Rule string

// The rules. Each is a rule the Dusk repository states in prose about how its
// own decisions are kept, encoded so it fails visibly rather than by memory.
const (
	RuleNumberMismatch  Rule = "number_mismatch"
	RuleTitleMissing    Rule = "title_missing"
	RuleDateMissing     Rule = "date_missing"
	RuleStatusMissing   Rule = "status_missing"
	RuleStatusUnknown   Rule = "status_unknown"
	RuleOptionsMissing  Rule = "options_missing"
	RuleRejectedMissing Rule = "rejected_missing"
	RuleBadMissing      Rule = "bad_missing"
	RuleIndexRowMissing Rule = "index_row_missing"
	RuleIndexRowOrphan  Rule = "index_row_orphan"
	RuleIndexLinkWrong  Rule = "index_link_wrong"
	RuleIndexTitleStale Rule = "index_title_stale"
	RuleSupersedeBroken Rule = "supersede_broken"
	RuleSupersedeOneWay Rule = "supersede_one_way"
	RuleAmendBroken     Rule = "amend_broken"
	RuleNumberGap       Rule = "number_gap"
)

// Finding is one violation, located well enough to fix.
type Finding struct {
	Rule   Rule   `json:"rule"`
	Number int    `json:"number,omitempty"`
	Path   string `json:"path,omitempty"`
	Says   string `json:"says"`
}

func (f Finding) String() string {
	where := f.Path
	if where == "" {
		where = "the log"
	}
	return fmt.Sprintf("%s: %s (%s)", where, f.Says, f.Rule)
}

// The section headings a record is checked for. Matched by text at any depth,
// because Dusk's first six records nest consequences one level deeper.
const (
	sectionOptions  = "Considered Options"
	sectionRejected = "Rejected because"
	sectionBad      = "Bad"
)

// Check reports every rule the log breaks. It reads and writes nothing, which
// is what lets it run against a repository nobody has agreed to let it touch.
func (l *Log) Check() []Finding {
	var found []Finding
	for _, record := range l.Records {
		found = append(found, l.checkRecord(record)...)
	}
	found = append(found, l.checkIndex()...)

	for _, number := range l.Gaps() {
		found = append(found, Finding{
			Rule:   RuleNumberGap,
			Number: number,
			Says:   fmt.Sprintf("no record is numbered %04d, and numbers below the highest are never free", number),
		})
	}

	sort.SliceStable(found, func(a, b int) bool { return found[a].Number < found[b].Number })
	return found
}

// CheckRecord reports what one record gets wrong, including the parts that can
// only be judged against the rest of the log.
func (l *Log) CheckRecord(record *Record) []Finding {
	found := l.checkRecord(record)

	if l.Index != nil && l.Index.Found {
		found = append(found, l.checkRow(record)...)
	}
	return found
}

func (l *Log) checkRecord(record *Record) []Finding {
	var found []Finding
	say := func(rule Rule, says string) {
		found = append(found, Finding{Rule: rule, Number: record.Number, Path: record.Path, Says: says})
	}

	// A record known only by its file name is not a malformed one. Reporting it
	// as missing every section would drown the records that really are.
	if !record.Loaded() {
		return nil
	}

	if record.Title == "" {
		say(RuleTitleMissing, "no title heading, so the index has nothing to call it")
	}
	if heading := record.HeadingNumber(); heading != 0 && heading != record.Number {
		say(RuleNumberMismatch, fmt.Sprintf("the file is %04d and the title says %d", record.Number, heading))
	}
	if record.Date == "" {
		say(RuleDateMissing, "no Date line, so when it was decided is unrecorded")
	}

	switch {
	case strings.TrimSpace(record.StatusText) == "":
		say(RuleStatusMissing, "no Status section, so a dead decision reads as live guidance")
	case record.State == Unknown:
		say(RuleStatusUnknown, fmt.Sprintf("the status names no state: %q", firstLine(record.StatusText)))
	}

	if !filled(record, sectionOptions) {
		say(RuleOptionsMissing, "no Considered Options section")
	}
	if !filled(record, sectionRejected) {
		say(RuleRejectedMissing, "no rejected options section, so what lost and why is not recorded")
	}
	if !filled(record, sectionBad) {
		say(RuleBadMissing, "no bad consequences, and a decision with no downsides has not been thought through")
	}

	found = append(found, l.checkLinks(record)...)
	return found
}

// checkLinks holds the supersede and amend graph to both ends agreeing. A
// record claiming to replace one that says nothing is the link that rots.
func (l *Log) checkLinks(record *Record) []Finding {
	var found []Finding
	say := func(rule Rule, says string) {
		found = append(found, Finding{Rule: rule, Number: record.Number, Path: record.Path, Says: says})
	}

	for _, number := range record.Supersedes {
		target := l.Find(number)
		if target == nil {
			say(RuleSupersedeBroken, fmt.Sprintf("it supersedes %04d, which no file claims", number))
			continue
		}
		if !holds(target.SupersededBy, record.Number) {
			say(RuleSupersedeOneWay, fmt.Sprintf("it supersedes %04d, whose own status does not say so", number))
		}
	}

	for _, number := range record.SupersededBy {
		target := l.Find(number)
		if target == nil {
			say(RuleSupersedeBroken, fmt.Sprintf("it is superseded by %04d, which no file claims", number))
			continue
		}
		if !holds(target.Supersedes, record.Number) {
			say(RuleSupersedeOneWay, fmt.Sprintf("it says %04d supersedes it, and %04d does not say so", number, number))
		}
	}

	for _, number := range record.Amends {
		if l.Find(number) == nil {
			say(RuleAmendBroken, fmt.Sprintf("it amends %04d, which no file claims", number))
		}
	}
	return found
}

func (l *Log) checkIndex() []Finding {
	if l.Index == nil || !l.Index.Found {
		return []Finding{{
			Rule: RuleIndexRowMissing,
			Says: "there is no index table, so nothing lists the decisions",
		}}
	}

	var found []Finding
	for _, record := range l.Records {
		found = append(found, l.checkRow(record)...)
	}

	for _, row := range l.Index.Rows {
		if l.Find(row.Number) == nil {
			found = append(found, Finding{
				Rule:   RuleIndexRowOrphan,
				Number: row.Number,
				Path:   l.Index.Path,
				Says:   fmt.Sprintf("the index lists %04d, and no file is numbered that", row.Number),
			})
		}
	}
	return found
}

func (l *Log) checkRow(record *Record) []Finding {
	row := l.Index.Row(record.Number)
	if row == nil {
		return []Finding{{
			Rule:   RuleIndexRowMissing,
			Number: record.Number,
			Path:   l.Index.Path,
			Says:   "the index has no row for it, so a reader never finds it",
		}}
	}

	var found []Finding
	if row.Link != record.FileName() {
		found = append(found, Finding{
			Rule:   RuleIndexLinkWrong,
			Number: record.Number,
			Path:   l.Index.Path,
			Says:   fmt.Sprintf("the index links %q and the file is %q", row.Link, record.FileName()),
		})
	}
	if record.Title != "" && !sameTitle(row.Title, record.Title) {
		found = append(found, Finding{
			Rule:   RuleIndexTitleStale,
			Number: record.Number,
			Path:   l.Index.Path,
			Says:   fmt.Sprintf("the index calls it %q and the file calls it %q", row.Title, record.Title),
		})
	}
	return found
}

// sameTitle compares by shared words. The decision column restates a title in
// fewer words on purpose, and anything stricter calls a real index stale.
func sameTitle(row, title string) bool {
	held, want := significant(row), significant(title)
	if len(held) == 0 || len(want) == 0 {
		return len(held) == len(want)
	}

	shared := 0
	for word := range held {
		if want[word] {
			shared++
		}
	}

	smaller := min(len(held), len(want))
	return shared*2 >= smaller
}

// noise is the words that carry no subject, so a paraphrase is judged on what
// it is about rather than on how it reads.
var noise = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "but": true, "by": true, "for": true, "from": true, "in": true,
	"is": true, "it": true, "its": true, "not": true, "of": true, "on": true,
	"or": true, "rather": true, "that": true, "the": true, "than": true,
	"their": true, "them": true, "they": true, "this": true, "to": true,
	"was": true, "what": true, "when": true, "which": true, "with": true,
}

func significant(text string) map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.Fields(strings.ToLower(text)) {
		word = strings.Trim(word, "`*_,.:;()[]\"'")
		if word != "" && !noise[word] {
			words[word] = true
		}
	}
	return words
}

func filled(record *Record, heading string) bool {
	body, ok := record.Section(heading)
	return ok && strings.TrimSpace(body) != ""
}

func holds(numbers []int, number int) bool {
	for _, held := range numbers {
		if held == number {
			return true
		}
	}
	return false
}

func firstLine(text string) string {
	if at := strings.IndexByte(text, '\n'); at >= 0 {
		return strings.TrimSpace(text[:at])
	}
	return strings.TrimSpace(text)
}
