package serve

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/structpb"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"
)

// fixture is a decision directory on disk. The plugin never opens it: a test
// reads it the way a calling agent would, and writes back what it hands over.
type fixture struct {
	root string
	dir  string
}

const fixtureIndex = `# Architecture Decision Records

Decisions are recorded as MADR records.

## Index

| # | Decision | In one line |
| --- | --- | --- |
| [0001](0001-store-in-sqlite.md) | Store the index in SQLite | Rebuildable, so it can be thrown away |
| [0002](0002-one-file-per-note.md) | One file per note | Two writers never touch one file |

## Writing one

Number sequentially and never reuse a number.
`

func record(number int, title, status string) string {
	return "# " + strconv.Itoa(number) + ". " + title + `

Date: 2026-08-11

## Status

` + status + `

## Context and Problem Statement

Something had to be decided.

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
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	root := t.TempDir()
	held := &fixture{root: root, dir: "adr"}

	held.write(t, "adr/0001-store-in-sqlite.md", record(1, "Store the index in SQLite", "Accepted"))
	held.write(t, "adr/0002-one-file-per-note.md", record(2, "One file per note", "Accepted"))
	held.write(t, "adr/README.md", fixtureIndex)
	return held
}

func (f *fixture) write(t *testing.T, name, content string) {
	t.Helper()

	full := filepath.Join(f.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("making %s: %v", filepath.Dir(full), err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}
}

func (f *fixture) read(t *testing.T, name string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return string(content)
}

// records is the parameter a caller builds by listing the directory, which is
// the only way this plugin ever sees a file.
func (f *fixture) records(t *testing.T) []any {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join(f.root, f.dir))
	if err != nil {
		t.Fatalf("listing %s: %v", f.dir, err)
	}

	var given []any
	for _, entry := range entries {
		name := f.dir + "/" + entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".md") || entry.Name() == "README.md" {
			continue
		}
		given = append(given, map[string]any{"path": name, "content": f.read(t, name)})
	}
	return given
}

func (f *fixture) index(t *testing.T) map[string]any {
	t.Helper()

	name := f.dir + "/README.md"
	return map[string]any{"path": name, "content": f.read(t, name)}
}

// corpus is what every action that reads a directory is given.
func (f *fixture) corpus(t *testing.T) map[string]any {
	t.Helper()
	return map[string]any{"records": f.records(t), "index": f.index(t)}
}

// apply writes back what the plugin handed over, which is the caller's job.
func (f *fixture) apply(t *testing.T, answer *Answer) {
	t.Helper()

	for _, written := range answer.Documents {
		f.write(t, written.Path, written.Content)
	}
}

// fingerprint is every file and its contents, so a test can assert that an
// action changed nothing on disk.
func (f *fixture) fingerprint(t *testing.T) string {
	t.Helper()

	var lines []string
	err := filepath.Walk(f.root, func(name string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		content, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		lines = append(lines, name+":"+string(content))
		return nil
	})
	if err != nil {
		t.Fatalf("walking the fixture: %v", err)
	}

	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func testServer() *Server {
	fixed := time.Date(2026, 8, 13, 0, 0, 0, 0, time.UTC)
	return &Server{Version: "test", Now: func() time.Time { return fixed }}
}

// invoke calls an action the way the host does, and reads the answer back out
// of the detail a caller receives.
func invoke(t *testing.T, action string, params map[string]any) (*Answer, *duskv1alpha1.InvokeResponse) {
	t.Helper()
	return invokeWith(t, action, params, nil)
}

// answer resumes an action that asked, the way Dusk does once somebody has
// replied or once it has found that nobody is there to.
func answer(t *testing.T, question *duskv1alpha1.Elicit, outcome string, values map[string]any) *duskv1alpha1.Elicited {
	t.Helper()

	given := &duskv1alpha1.Elicited{Token: question.GetToken(), Outcome: outcome}
	if values != nil {
		shaped, err := structpb.NewStruct(values)
		if err != nil {
			t.Fatalf("building an answer: %v", err)
		}
		given.Values = shaped
	}
	return given
}

func invokeWith(t *testing.T, action string, params map[string]any, given *duskv1alpha1.Elicited) (*Answer, *duskv1alpha1.InvokeResponse) {
	t.Helper()

	shaped, err := structpb.NewStruct(params)
	if err != nil {
		t.Fatalf("building parameters: %v", err)
	}

	response, err := testServer().Invoke(t.Context(), &duskv1alpha1.InvokeRequest{
		Action: action, Params: shaped, Elicited: given,
	})
	if err != nil {
		t.Fatalf("invoking %s: %v", action, err)
	}

	answer := &Answer{}
	if response.GetDetail() != nil {
		encoded, err := json.Marshal(response.GetDetail().AsMap())
		if err != nil {
			t.Fatalf("reading the detail of %s: %v", action, err)
		}
		if err := json.Unmarshal(encoded, answer); err != nil {
			t.Fatalf("reading the detail of %s: %v", action, err)
		}
	}
	return answer, response
}

func pad(number int) string { return fmt.Sprintf("%04d", number) }
