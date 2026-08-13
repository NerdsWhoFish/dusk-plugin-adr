package serve

import (
	"reflect"
	"strings"
	"testing"
)

func TestAListIsReadFromEitherShape(t *testing.T) {
	tests := []struct {
		name  string
		given any
		want  []string
	}{
		{
			name:  "an array",
			given: []any{"An LRU.", "A read replica."},
			want:  []string{"An LRU.", "A read replica."},
		},
		{
			name:  "one item per line",
			given: "An LRU.\nA read replica.\nDo nothing.",
			want:  []string{"An LRU.", "A read replica.", "Do nothing."},
		},
		{
			name:  "a single item",
			given: "An LRU.",
			want:  []string{"An LRU."},
		},
		{
			name:  "blank lines between items",
			given: "\nAn LRU.\n\n   \nA read replica.\n",
			want:  []string{"An LRU.", "A read replica."},
		},
		{
			name:  "bullets somebody typed",
			given: "- An LRU.\n* A read replica.\n• Do nothing.",
			want:  []string{"An LRU.", "A read replica.", "Do nothing."},
		},
		{
			name:  "numbers somebody typed",
			given: "1. An LRU.\n2) A read replica.",
			want:  []string{"An LRU.", "A read replica."},
		},
		{
			name:  "an array somebody bulleted anyway",
			given: []any{"- An LRU.", "2. A read replica."},
			want:  []string{"An LRU.", "A read replica."},
		},
		// A comma is inside an item rather than between two (ADR-0009).
		{
			name:  "a sentence with commas in it",
			given: "Rejected on lifecycle, dependency weight, and disk.",
			want:  []string{"Rejected on lifecycle, dependency weight, and disk."},
		},
		// An array states its own boundaries, so a line break inside one of its
		// items is part of that item rather than the start of the next.
		{
			name:  "an array item written across two lines",
			given: []any{"It costs more.\nThe cost lands on somebody else."},
			want:  []string{"It costs more.\nThe cost lands on somebody else."},
		},
		{
			name:  "numbers passed as numbers",
			given: []any{float64(1), float64(4)},
			want:  []string{"1", "4"},
		},
		{
			name:  "nothing at all",
			given: nil,
			want:  []string{},
		},
		{
			name:  "an empty string",
			given: "   \n\n",
			want:  []string{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := listOf(test.given); !reflect.DeepEqual(got, test.want) {
				t.Errorf("read %#v, want %#v", got, test.want)
			}
		})
	}
}

// TestADR0011_AListArrivesAsAnArrayOrAsOnePerLine holds the rule that the two
// ways a list reaches this plugin agree. An agent that learned the shape by
// answering a question passes that same text as a parameter next time.
func TestADR0011_AListArrivesAsAnArrayOrAsOnePerLine(t *testing.T) {
	held := newFixture(t)

	arrays, response := invoke(t, ActionRender, with(draft(), held.corpus(t)))
	if !response.GetOk() {
		t.Fatalf("render refused the arrays: %s", response.GetMessage())
	}

	written := with(draft(), held.corpus(t))
	for _, name := range []string{"options", "good", "bad", "rejected"} {
		written[name] = strings.Join(listOf(written[name]), "\n")
	}

	lines, response := invoke(t, ActionRender, written)
	if !response.GetOk() {
		t.Fatalf("render refused the same lists as text: %s", response.GetMessage())
	}
	if len(lines.Missing) > 0 {
		t.Errorf("it reported %v missing, and they were all supplied", lines.Missing)
	}
	if lines.Documents[0].Content != arrays.Documents[0].Content {
		t.Errorf("the two shapes wrote different records:\n%s", lines.Documents[0].Content)
	}

	// The schema says so as well, because a caller reads that rather than this.
	property, _ := propertiesOf(ActionRender)["options"].(map[string]any)
	if !listed(property) || !takes(property, "string") {
		t.Errorf("options is declared as %v, and a string is accepted", property["type"])
	}
	if about, _ := property["description"].(string); !strings.Contains(about, EitherShape) {
		t.Errorf("options does not say both shapes are read: %q", about)
	}
}

func takes(property map[string]any, shape string) bool {
	held, _ := property["type"].([]any)
	for _, value := range held {
		if value == shape {
			return true
		}
	}
	return false
}
