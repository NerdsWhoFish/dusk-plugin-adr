package serve

import (
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/types/known/structpb"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"
)

// missingLists is a record with everything a lookup can supply and nothing a
// judgement can, which is exactly what an agent has before it asks anybody.
func missingLists(t *testing.T) map[string]any {
	t.Helper()

	held := newFixture(t)
	params := with(draft(), held.corpus(t))
	for _, name := range []string{"options", "good", "bad", "rejected"} {
		delete(params, name)
	}
	return params
}

func TestAskingPutsEverythingMissingInOneQuestion(t *testing.T) {
	_, response := invoke(t, ActionRender, missingLists(t))

	question := response.GetElicit()
	if question == nil {
		t.Fatal("nothing was asked")
	}
	if response.GetDone() || response.GetOk() {
		t.Error("a question is not a finished action")
	}
	if len(response.GetDetail().GetFields()) != 0 {
		t.Error("a turn that ends in a question should carry no result")
	}

	if !strings.Contains(question.GetPrompt(), "Recording a decision in adr, as ADR-0003.") {
		t.Errorf("the prompt does not say what is being written: %q", question.GetPrompt())
	}
	if !strings.Contains(question.GetPrompt(), "one item per line") {
		t.Error("the prompt does not say how a list is written")
	}
	if !strings.Contains(question.GetPrompt(), "rather than giving a reason nobody gave") {
		t.Error("the prompt does not warn against inventing one")
	}

	// One question rather than one per field: the budget is four turns and a
	// record wants eight answers.
	wanted := []string{"bad", "good", "options", "rejected"}
	if got := fieldsOf(question); !reflect.DeepEqual(sorted(got), wanted) {
		t.Errorf("it asked for %v, want %v", got, wanted)
	}
}

// TestADR0009_AListIsAskedForAsOneItemPerLine holds the shape that gets an
// array through a contract carrying primitives only.
func TestADR0009_AListIsAskedForAsOneItemPerLine(t *testing.T) {
	_, response := invoke(t, ActionRender, missingLists(t))
	question := response.GetElicit()

	properties, _ := question.GetSchema().AsMap()["properties"].(map[string]any)
	for _, name := range []string{"options", "good", "bad", "rejected"} {
		property, ok := properties[name].(map[string]any)
		if !ok {
			t.Fatalf("%s was not asked for", name)
		}
		if property["type"] != "string" {
			t.Errorf("%s is asked for as %v, and elicitation carries primitives only", name, property["type"])
		}
		if about, _ := property["description"].(string); !strings.HasSuffix(about, "One per line.") {
			t.Errorf("%s does not say how to write a list: %q", name, about)
		}
	}
}

func TestAnsweredListsAreSplitAndUnbulleted(t *testing.T) {
	params := missingLists(t)
	_, asked := invoke(t, ActionRender, params)

	given := answer(t, asked.GetElicit(), Accepted, map[string]any{
		"options":  "**Keep it as it is.**\n**Change it.**",
		"good":     "It is faster.",
		"bad":      "It costs more, and the cost lands on somebody else.",
		"rejected": "- Option 1 lost because nothing would have happened.\n2. Option 2 was never really on the table.",
	})

	result, response := invokeWith(t, ActionRender, params, given)
	if !response.GetOk() {
		t.Fatalf("render refused after being answered: %s", response.GetMessage())
	}

	written := result.Documents[0].Content
	for _, wanted := range []string{
		"1. **Keep it as it is.**\n2. **Change it.**",
		"- It costs more, and the cost lands on somebody else.",
		"- Option 1 lost because nothing would have happened.",
		"- Option 2 was never really on the table.",
	} {
		if !strings.Contains(written, wanted) {
			t.Errorf("the record does not contain %q:\n%s", wanted, written)
		}
	}
	if strings.Contains(written, "- - Option 1") || strings.Contains(written, "- 2. Option 2") {
		t.Error("a bullet somebody typed was left in the record")
	}
}

// A comma cannot be the separator: a rejected option is a sentence and there
// are commas inside this one.
func TestACommaInsideAnItemSurvives(t *testing.T) {
	params := missingLists(t)
	_, asked := invoke(t, ActionRender, params)

	given := answer(t, asked.GetElicit(), Accepted, map[string]any{
		"options":  "One.\nTwo.",
		"good":     "Fast.",
		"bad":      "Slow, in the case nobody measured, which is the common one.",
		"rejected": "Option 2 lost on lifecycle, dependency weight, and disk.",
	})

	result, _ := invokeWith(t, ActionRender, params, given)
	if !strings.Contains(result.Documents[0].Content,
		"- Option 2 lost on lifecycle, dependency weight, and disk.") {
		t.Errorf("an item was split on its commas:\n%s", result.Documents[0].Content)
	}
}

func TestHowAQuestionCanEnd(t *testing.T) {
	tests := []struct {
		name    string
		outcome string
		values  map[string]any
		says    string
	}{
		{
			name:    "declined",
			outcome: Declined,
			says:    "declined, so nothing was written",
		},
		{
			name:    "cancelled",
			outcome: Cancelled,
			says:    "the question was closed",
		},
		{
			name:    "nobody attached",
			outcome: Unsupported,
			says:    "nobody was attached to answer",
		},
		{
			name:    "answered blank twice",
			outcome: Accepted,
			values:  map[string]any{"options": "", "good": "", "bad": "", "rejected": ""},
			says:    "still empty after being asked 2 times",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			params := missingLists(t)
			_, asked := invoke(t, ActionRender, params)

			result, response := invokeWith(t, ActionRender, params,
				answer(t, asked.GetElicit(), test.outcome, test.values))

			// A blank answer earns one more question before it is given up on.
			if test.outcome == Accepted {
				if response.GetElicit() == nil {
					t.Fatal("a blank answer was given up on at the first turn")
				}
				result, response = invokeWith(t, ActionRender, params,
					answer(t, response.GetElicit(), Accepted, test.values))
			}

			if response.GetOk() {
				t.Fatalf("a record was written anyway: %s", response.GetMessage())
			}
			if response.GetElicit() != nil {
				t.Fatal("it asked again rather than stopping")
			}
			if len(result.Documents) != 0 {
				t.Error("something was handed back to write")
			}
			if !strings.Contains(response.GetMessage(), test.says) {
				t.Errorf("it said %q, want it to mention %q", response.GetMessage(), test.says)
			}
			if result.Needs == nil {
				t.Error("it did not say what it still needed")
			}
		})
	}
}

func TestAnAnswerToADifferentQuestionIsRefused(t *testing.T) {
	params := missingLists(t)
	_, asked := invoke(t, ActionRender, params)

	_, response := invokeWith(t, ActionAmend, map[string]any{}, answer(t, asked.GetElicit(), Accepted, nil))
	if response.GetOk() {
		t.Fatal("an answer to another action's question was folded in")
	}
	if !strings.Contains(response.GetMessage(), "render") {
		t.Errorf("the refusal does not name the action that asked: %q", response.GetMessage())
	}
}

func TestAnUnreadableTokenIsRefused(t *testing.T) {
	_, response := invokeWith(t, ActionRender, missingLists(t),
		answer(t, questionWithToken("not a token"), Accepted, nil))

	if response.GetOk() {
		t.Fatal("an answer carrying a token this plugin never issued was accepted")
	}
	if !strings.Contains(response.GetMessage(), "did not issue") {
		t.Errorf("the refusal is unclear: %q", response.GetMessage())
	}
}

// Correcting and retiring ask too, because a reason nobody gave is the same
// failure as a rejected option nobody gave.
func TestCorrectingAndRetiringAskAsWell(t *testing.T) {
	held := newFixture(t)
	one := map[string]any{
		"path": "adr/0001-store-in-sqlite.md", "content": held.read(t, "adr/0001-store-in-sqlite.md"),
	}

	tests := []struct {
		action string
		wanted string
	}{
		{ActionAmend, "Correcting ADR-0001, Store the index in SQLite."},
		{ActionRetire, "Retiring ADR-0001, Store the index in SQLite."},
	}

	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			_, response := invoke(t, test.action, map[string]any{"record": one})

			question := response.GetElicit()
			if question == nil {
				t.Fatal("nothing was asked")
			}
			if !strings.Contains(question.GetPrompt(), test.wanted) {
				t.Errorf("the prompt is %q, want it to name the record", question.GetPrompt())
			}
		})
	}
}

// A preview never asks: it says what it would want instead (ADR-0046).
func TestPreviewingAnAskingActionSaysWhatItWouldWant(t *testing.T) {
	shaped := previewOf(t, ActionRender, missingLists(t))

	if !shaped.GetSupported() {
		t.Fatal("previewing is unsupported")
	}
	if !strings.Contains(shaped.GetSummary(), "it would ask for bad, good, options and rejected") {
		t.Errorf("the preview does not say what it would ask: %q", shaped.GetSummary())
	}
}

func questionWithToken(token string) *duskv1alpha1.Elicit {
	return &duskv1alpha1.Elicit{Token: token}
}

func previewOf(t *testing.T, action string, params map[string]any) *duskv1alpha1.DryRunResponse {
	t.Helper()

	shaped, err := structpb.NewStruct(params)
	if err != nil {
		t.Fatalf("building parameters: %v", err)
	}

	previewed, err := testServer().DryRun(t.Context(), &duskv1alpha1.DryRunRequest{
		Action: action, Params: shaped,
	})
	if err != nil {
		t.Fatalf("previewing %s: %v", action, err)
	}
	return previewed
}

func sorted(names []string) []string {
	held := append([]string(nil), names...)
	for at := 1; at < len(held); at++ {
		for back := at; back > 0 && held[back] < held[back-1]; back-- {
			held[back], held[back-1] = held[back-1], held[back]
		}
	}
	return held
}
