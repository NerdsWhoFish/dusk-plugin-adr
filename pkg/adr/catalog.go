package adr

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/NerdsWhoFish/dusk-plugin-sdk/conformance"
	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The kinds this package emits. A record is a decision; a log is the directory
// of them plus the index that lists them.
const (
	KindRecord = "adr"
	KindLog    = "adr_log"
)

// The relation types. Only the direction the file states is emitted, because
// Dusk answers neighbours from either end of an edge.
const (
	RelationSupersedes = "supersedes"
	RelationAmends     = "amends"
	RelationContains   = "contains"
)

// Origin is where a log was read from, and what a link to a file looks like.
type Origin struct {
	Source     string
	Namespace  string
	Version    string
	ObservedAt time.Time

	// Link builds a browsable URL for a path in the repository. Nil means the
	// entities carry no url, which is the honest answer for a local directory.
	Link func(filePath string) string
}

// LogRef is the ref of the log itself.
func (l *Log) LogRef(namespace string) string {
	return conformance.CanonicalRef(KindLog, namespace, logName(l.Directory))
}

// RecordRef is the ref of one record. The name is the number, because the
// number never changes and the slug does.
func RecordRef(namespace string, number int) string {
	return conformance.CanonicalRef(KindRecord, namespace, pad(number))
}

// NumberFromRef reads which record a ref names.
func NumberFromRef(ref string) (int, error) {
	kind, _, name, err := conformance.ParseRef(ref)
	if err != nil {
		return 0, err
	}
	if kind != KindRecord {
		return 0, fmt.Errorf("adr: %q names a %s, not a record", ref, kind)
	}

	number, err := strconv.Atoi(name)
	if err != nil {
		return 0, fmt.Errorf("adr: %q does not end in a record number", ref)
	}
	return number, nil
}

// Batch is everything this log contributes to the catalog.
func (l *Log) Batch(origin Origin) *duskv1alpha1.IngestBatch {
	findings := l.Check()
	byNumber := map[int][]Finding{}
	for _, finding := range findings {
		byNumber[finding.Number] = append(byNumber[finding.Number], finding)
	}

	batch := &duskv1alpha1.IngestBatch{SchemaVersion: conformance.SchemaVersion}
	logRef := l.LogRef(origin.Namespace)

	batch.Entities = append(batch.Entities, l.logEntity(origin, logRef, findings))
	for _, record := range l.Records {
		batch.Entities = append(batch.Entities, l.recordEntity(origin, record, byNumber[record.Number]))
	}
	batch.Relations = l.relations(origin, logRef)
	return batch
}

func (l *Log) logEntity(origin Origin, ref string, findings []Finding) *duskv1alpha1.Entity {
	_, namespace, name, _ := conformance.ParseRef(ref)

	attributes := map[string]any{
		"directory":     l.Directory,
		"records":       len(l.Records),
		"highest":       l.Highest(),
		"next":          l.Next(),
		"gaps":          numbers(l.Gaps()),
		"problems":      len(findings),
		"conforms":      len(findings) == 0,
		"states":        states(l.Records),
		"has_index":     l.Index != nil && l.Index.Found,
		"indexed_rows":  rowCount(l.Index),
		"index_matches": indexMatches(findings),
	}
	if l.Index != nil {
		attributes["index_path"] = l.Index.Path
	}
	if origin.Link != nil && l.Index != nil {
		attributes["url"] = origin.Link(l.Index.Path)
	}

	return &duskv1alpha1.Entity{
		Ref:         ref,
		Kind:        KindLog,
		Namespace:   namespace,
		Name:        name,
		Title:       "Decisions in " + l.Directory,
		Description: describeLog(l, findings),
		Attributes:  attributesOf(attributes),
		Provenance:  provenanceOf(origin),
	}
}

func (l *Log) recordEntity(origin Origin, record *Record, findings []Finding) *duskv1alpha1.Entity {
	ref := RecordRef(origin.Namespace, record.Number)
	_, namespace, name, _ := conformance.ParseRef(ref)

	attributes := map[string]any{
		"number":     record.Number,
		"state":      string(record.State),
		"date":       record.Date,
		"path":       record.Path,
		"slug":       record.Slug,
		"amendments": len(record.Amendments),
		"conforms":   len(findings) == 0,
		"problems":   says(findings),
	}
	if len(record.Supersedes) > 0 {
		attributes["supersedes"] = numbers(record.Supersedes)
	}
	if replaced := l.SupersededBy(record); len(replaced) > 0 {
		attributes["superseded_by"] = numbers(replaced)
	}
	if len(record.Amends) > 0 {
		attributes["amends"] = numbers(record.Amends)
	}
	if len(record.AmendedBy) > 0 {
		attributes["amended_by"] = numbers(record.AmendedBy)
	}
	if origin.Link != nil {
		attributes["url"] = origin.Link(record.Path)
	}

	return &duskv1alpha1.Entity{
		Ref:         ref,
		Kind:        KindRecord,
		Namespace:   namespace,
		Name:        name,
		Title:       record.Title,
		Description: describeRecord(record),
		Attributes:  attributesOf(attributes),
		Provenance:  provenanceOf(origin),
	}
}

// relations builds the graph. An edge is emitted once however many records
// claim it, because either side of a supersede may state it and a well formed
// pair states both.
func (l *Log) relations(origin Origin, logRef string) []*duskv1alpha1.Relation {
	var built []*duskv1alpha1.Relation
	seen := map[string]bool{}

	edge := func(from, to, kind string) {
		key := from + " " + kind + " " + to
		if seen[key] {
			return
		}
		seen[key] = true
		built = append(built, &duskv1alpha1.Relation{
			From: from, To: to, Type: kind, Provenance: provenanceOf(origin),
		})
	}

	for _, record := range l.Records {
		from := RecordRef(origin.Namespace, record.Number)
		edge(logRef, from, RelationContains)

		for _, number := range l.held(record.Supersedes) {
			edge(from, RecordRef(origin.Namespace, number), RelationSupersedes)
		}
		for _, number := range l.held(record.SupersededBy) {
			edge(RecordRef(origin.Namespace, number), from, RelationSupersedes)
		}
		for _, number := range l.held(record.Amends) {
			edge(from, RecordRef(origin.Namespace, number), RelationAmends)
		}
	}
	return built
}

// held drops references to records that are not there. A dangling edge is a
// finding rather than a relation to nowhere.
func (l *Log) held(numbers []int) []int {
	var kept []int
	for _, number := range numbers {
		if l.Find(number) != nil {
			kept = append(kept, number)
		}
	}
	return kept
}

// describeRecord prefers the one line the index gives a record, because it was
// written for exactly this and nothing in the file reproduces it.
func describeRecord(record *Record) string {
	if strings.TrimSpace(record.Summary) != "" {
		return record.Summary
	}
	if context, ok := record.Section("Context and Problem Statement"); ok {
		return firstSentence(context)
	}
	return record.Title
}

func describeLog(log *Log, findings []Finding) string {
	said := "The decision record for this repository."
	if len(log.Records) > 0 {
		said += " " + plural(len(log.Records), "record") + ", the highest numbered " + pad(log.Highest()) + "."
	}
	if len(findings) > 0 {
		said += " " + plural(len(findings), "thing") + " the rules say is wrong."
	}
	return said
}

func provenanceOf(origin Origin) *duskv1alpha1.Provenance {
	return &duskv1alpha1.Provenance{
		Source:     origin.Source,
		Version:    origin.Version,
		ObservedAt: timestamppb.New(origin.ObservedAt),
	}
}

func attributesOf(values map[string]any) *structpb.Struct {
	built, err := structpb.NewStruct(values)
	if err != nil {
		return nil
	}
	return built
}

func numbers(values []int) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func says(findings []Finding) []any {
	out := make([]any, 0, len(findings))
	for _, finding := range findings {
		out = append(out, finding.Says)
	}
	return out
}

func states(records []*Record) map[string]any {
	counted := map[string]any{}
	for _, record := range records {
		held, _ := counted[string(record.State)].(int)
		counted[string(record.State)] = held + 1
	}
	return counted
}

func rowCount(index *Index) int {
	if index == nil {
		return 0
	}
	return len(index.Rows)
}

func indexMatches(findings []Finding) bool {
	for _, finding := range findings {
		switch finding.Rule {
		case RuleIndexRowMissing, RuleIndexRowOrphan, RuleIndexLinkWrong, RuleIndexTitleStale:
			return false
		}
	}
	return true
}
