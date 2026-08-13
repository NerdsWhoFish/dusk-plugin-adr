package adr

import (
	"fmt"
	"strings"

	"github.com/NerdsWhoFish/dusk-plugin-sdk/conformance"
)

// The kinds a caller declares. A record is a decision; a log is the directory
// of them plus the index that lists them.
const (
	KindRecord = "adr"
	KindLog    = "adr_log"
)

// The relation types. Each is stated once, in the direction the file states it,
// because Dusk answers neighbours from either end of an edge.
const (
	RelationSupersedes = "supersedes"
	RelationAmends     = "amends"
	RelationContains   = "contains"
)

// Edge is one outbound relation, which is the only direction a declaration may
// state.
type Edge struct {
	Type string `json:"type"`
	To   string `json:"to"`
}

// Shape is one entity for the caller to declare. Attribute values are strings
// because Dusk's declare tool takes map[string]string and nothing wider.
type Shape struct {
	Ref         string            `json:"ref"`
	Kind        string            `json:"kind"`
	Namespace   string            `json:"namespace"`
	Name        string            `json:"name"`
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
	Relations   []Edge            `json:"relations,omitempty"`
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

// Shapes is everything a caller should declare for this log, the log first.
// Nothing here is written by this package: the caller owns every file.
func (l *Log) Shapes(namespace, baseURL string) []Shape {
	findings := l.Check()
	byNumber := map[int][]Finding{}
	for _, finding := range findings {
		byNumber[finding.Number] = append(byNumber[finding.Number], finding)
	}

	shapes := []Shape{l.logShape(namespace, baseURL, findings)}
	for _, record := range l.Records {
		shapes = append(shapes, l.recordShape(record, namespace, baseURL, byNumber[record.Number]))
	}
	return shapes
}

func (l *Log) logShape(namespace, baseURL string, findings []Finding) Shape {
	ref := l.LogRef(namespace)
	_, _, name, _ := conformance.ParseRef(ref)

	attributes := map[string]string{
		"records":  fmt.Sprint(len(l.Records)),
		"highest":  pad(l.Highest()),
		"next":     pad(l.Next()),
		"problems": fmt.Sprint(len(findings)),
	}
	set(attributes, "directory", l.Directory)
	set(attributes, "gaps", joinNumbers(l.Gaps()))

	if l.Index != nil {
		set(attributes, "index_path", l.Index.Path)
		set(attributes, "url", link(baseURL, l.Index.Path))
	}

	shape := Shape{
		Ref: ref, Kind: KindLog, Namespace: namespace, Name: name,
		Title:       "Decisions in " + l.Directory,
		Description: describeLog(l, findings),
		Attributes:  attributes,
	}
	for _, record := range l.Records {
		shape.Relations = append(shape.Relations, Edge{
			Type: RelationContains, To: RecordRef(namespace, record.Number),
		})
	}
	return shape
}

func (l *Log) recordShape(record *Record, namespace, baseURL string, findings []Finding) Shape {
	ref := RecordRef(namespace, record.Number)
	_, _, name, _ := conformance.ParseRef(ref)

	attributes := map[string]string{
		"number": pad(record.Number),
		"state":  string(record.State),
	}
	set(attributes, "date", record.Date)
	set(attributes, "path", record.Path)
	set(attributes, "url", link(baseURL, record.Path))
	set(attributes, "supersedes", joinNumbers(record.Supersedes))
	set(attributes, "superseded_by", joinNumbers(l.SupersededBy(record)))
	set(attributes, "amends", joinNumbers(record.Amends))
	set(attributes, "amended_by", joinNumbers(record.AmendedBy))

	if len(record.Amendments) > 0 {
		attributes["amendments"] = fmt.Sprint(len(record.Amendments))
	}
	if len(findings) > 0 {
		attributes["problems"] = strings.Join(saysOf(findings), "; ")
	}

	return Shape{
		Ref: ref, Kind: KindRecord, Namespace: namespace, Name: name,
		Title:       record.Title,
		Description: describeRecord(record),
		Attributes:  attributes,
		Relations:   l.edgesOf(record, namespace),
	}
}

// edgesOf states each relation once, outbound, whichever end claimed it. Only
// outbound relations are declarable, so a record that says it was superseded
// puts the edge on its successor rather than on itself.
func (l *Log) edgesOf(record *Record, namespace string) []Edge {
	replaced := l.held(record.Supersedes)
	for _, other := range l.Records {
		if holds(other.SupersededBy, record.Number) {
			replaced = mergeNumbers(replaced, other.Number)
		}
	}

	var edges []Edge
	for _, number := range replaced {
		edges = append(edges, Edge{Type: RelationSupersedes, To: RecordRef(namespace, number)})
	}
	for _, number := range l.held(record.Amends) {
		edges = append(edges, Edge{Type: RelationAmends, To: RecordRef(namespace, number)})
	}
	return edges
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

// link is where a file is read. Empty when the caller gave no base, because a
// url attribute that goes nowhere is worse than none.
func link(baseURL, filePath string) string {
	if strings.TrimSpace(baseURL) == "" || filePath == "" {
		return ""
	}
	return strings.TrimSuffix(baseURL, "/") + "/" + strings.TrimPrefix(filePath, "/")
}

func set(attributes map[string]string, name, value string) {
	if strings.TrimSpace(value) != "" {
		attributes[name] = value
	}
}

func joinNumbers(numbers []int) string {
	said := make([]string, 0, len(numbers))
	for _, number := range numbers {
		said = append(said, pad(number))
	}
	return strings.Join(said, ", ")
}

func saysOf(findings []Finding) []string {
	said := make([]string, 0, len(findings))
	for _, finding := range findings {
		said = append(said, finding.Says)
	}
	return said
}
