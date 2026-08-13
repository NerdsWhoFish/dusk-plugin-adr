package serve

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/adr"
)

// The caps on what one call may carry. A whole decision directory is the
// expected input and the corpus this was built on is 45 files of about 230 KB.
const (
	MaxDocuments = 1000
	MaxBytes     = 4 << 20
)

// DefaultDirectory is where records live when the paths do not say otherwise.
const DefaultDirectory = "adr"

// Document is one file, passed in by the caller or handed back for it to write.
// This plugin never opens a file, so a path is a name rather than a location.
type Document struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Needed is what an action could not run without, in the shape a JSON schema
// carries so it can become an elicitation request without being rewritten.
type Needed struct {
	Type       string         `json:"type"`
	Required   []string       `json:"required"`
	Properties map[string]any `json:"properties"`
}

// Missing reports which required fields are absent, described rather than
// guessed at. An agent that invents a rejected option nobody considered is the
// failure this exists to prevent.
func Missing(properties, params map[string]any, required ...string) *Needed {
	want := &Needed{Type: "object", Properties: map[string]any{}}

	for _, name := range required {
		if given(params[name]) {
			continue
		}
		want.Required = append(want.Required, name)

		if property, ok := properties[name]; ok {
			want.Properties[name] = property
		} else {
			want.Properties[name] = map[string]any{"type": "string"}
		}
	}

	if len(want.Required) == 0 {
		return nil
	}
	sort.Strings(want.Required)
	return want
}

func given(value any) bool {
	switch held := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(held) != ""
	case []any:
		return len(held) > 0
	case map[string]any:
		return len(held) > 0
	}
	return true
}

// documents reads a list of files, refusing more than one call should carry.
func documents(params map[string]any, name string) ([]Document, error) {
	held, _ := params[name].([]any)

	total := 0
	read := make([]Document, 0, len(held))
	for _, value := range held {
		document, ok := asDocument(value)
		if !ok {
			continue
		}
		total += len(document.Content)
		read = append(read, document)
	}

	switch {
	case len(read) > MaxDocuments:
		return nil, fmt.Errorf("%s carries %d files and the limit is %d", name, len(read), MaxDocuments)
	case total > MaxBytes:
		return nil, fmt.Errorf("%s carries %d bytes and the limit is %d", name, total, MaxBytes)
	}
	return read, nil
}

func document(params map[string]any, name string) (Document, bool) {
	return asDocument(params[name])
}

func asDocument(value any) (Document, bool) {
	held, ok := value.(map[string]any)
	if !ok {
		return Document{}, false
	}

	filePath, _ := held["path"].(string)
	content, _ := held["content"].(string)
	if strings.TrimSpace(filePath) == "" {
		return Document{}, false
	}
	return Document{Path: strings.TrimSpace(filePath), Content: content}, true
}

// logFrom builds a log out of what the caller passed in. A record may arrive as
// a path with no text, which is what listing a directory gives you.
func logFrom(params map[string]any) (*adr.Log, error) {
	given, err := corpus(params)
	if err != nil {
		return nil, err
	}

	var records []*adr.Record
	for _, held := range given {
		if !adr.IsRecord(held.Path) {
			return nil, fmt.Errorf("%q is not named NNNN-slug.md, so it has no number", held.Path)
		}
		record, err := adr.Parse(held.Path, []byte(held.Content))
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}

	directory := directoryOf(params, given)
	index := adr.ParseIndex(directory+"/"+indexName(params), nil)
	if held, ok := document(params, "index"); ok {
		index = adr.ParseIndex(held.Path, []byte(held.Content))
	}
	return adr.NewLog(directory, records, index), nil
}

// corpus is every record the caller named, however it named them. A path given
// twice keeps the copy that carries text.
func corpus(params map[string]any) ([]Document, error) {
	given, err := documents(params, "records")
	if err != nil {
		return nil, err
	}

	held := map[string]Document{}
	for _, document := range given {
		held[document.Path] = document
	}
	for _, named := range listOf(params["paths"]) {
		if _, seen := held[named]; !seen {
			held[named] = Document{Path: named}
		}
	}

	joined := make([]Document, 0, len(held))
	for _, document := range held {
		joined = append(joined, document)
	}
	sort.Slice(joined, func(a, b int) bool { return joined[a].Path < joined[b].Path })
	return joined, nil
}

// directoryOf takes the caller's word for it, and otherwise reads it off the
// paths, which is what a caller listing a directory already has.
func directoryOf(params map[string]any, given []Document) string {
	if said := text(params, "directory"); said != "" {
		return strings.Trim(said, "/")
	}
	for _, held := range given {
		if directory := path.Dir(held.Path); directory != "." && directory != "/" {
			return strings.Trim(directory, "/")
		}
	}
	return DefaultDirectory
}

func indexName(params map[string]any) string {
	if said := text(params, "index_name"); said != "" {
		return said
	}
	return "README.md"
}

// numbersFrom reads the numbers already in use, from whichever shape a caller
// has to hand.
func numbersFrom(params map[string]any) ([]int, error) {
	var found []int
	for _, said := range listOf(params["numbers"]) {
		if number, ok := whole(said); ok {
			found = append(found, number)
		}
	}

	given, err := corpus(params)
	if err != nil {
		return nil, err
	}
	for _, held := range given {
		if number, err := adr.NumberOf(held.Path); err == nil {
			found = append(found, number)
		}
	}

	sort.Ints(found)
	return found, nil
}

// listOf is the one place a list is read, whichever shape it arrived in. An
// array keeps the boundaries the caller drew, and a string is one item per
// line, which is the only shape an elicited answer has (ADR-0011).
func listOf(value any) []string {
	switch held := value.(type) {
	case string:
		return itemsOf(strings.Split(held, "\n"))
	case []any:
		lines := make([]string, 0, len(held))
		for _, value := range held {
			lines = append(lines, scalarOf(value))
		}
		return itemsOf(lines)
	}
	return []string{}
}

// itemsOf reads every item the same way whichever shape it came in: a blank
// one is not an item, and a bullet or a number typed in front of it comes off.
func itemsOf(lines []string) []string {
	items := make([]string, 0, len(lines))
	for _, line := range lines {
		if item := strings.TrimSpace(marker.ReplaceAllString(line, "")); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// marker is the bullet or number somebody types in front of a line without
// being asked to. Leaving it in puts "- " inside the record.
var marker = regexp.MustCompile(`^\s*(?:[-*\x{2022}]|\d+[.)])\s+`)

// scalarOf reads a list element that is not text, which is a number a caller
// passed as one. Anything else is not an item.
func scalarOf(value any) string {
	switch held := value.(type) {
	case string:
		return held
	case float64, int:
		return fmt.Sprint(held)
	}
	return ""
}

func whole(value any) (int, bool) {
	switch held := value.(type) {
	case float64:
		return int(held), true
	case int:
		return held, true
	case string:
		number, err := strconv.Atoi(strings.TrimSpace(held))
		return number, err == nil
	}
	return 0, false
}

func text(params map[string]any, name string) string {
	said, _ := params[name].(string)
	return strings.TrimSpace(said)
}

func texts(params map[string]any, name string) []string {
	return listOf(params[name])
}

func number(params map[string]any, name string) int {
	held, _ := whole(params[name])
	return held
}

// summariesFrom reads the one line per record a caller wants in the index.
func summariesFrom(params map[string]any) map[int]string {
	written := map[int]string{}
	held, _ := params["summaries"].(map[string]any)

	for name, value := range held {
		count, err := strconv.Atoi(strings.TrimLeft(strings.TrimSpace(name), "0"))
		said, ok := value.(string)
		if err == nil && ok {
			written[count] = said
		}
	}
	return written
}

// detail encodes an answer through JSON, so the shape a caller reads is the
// shape the Go type declares rather than a second hand copy of it.
func detail(value any) *structpb.Struct {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}

	held := map[string]any{}
	if err := json.Unmarshal(encoded, &held); err != nil {
		return nil
	}

	built, err := structpb.NewStruct(held)
	if err != nil {
		return nil
	}
	return built
}
