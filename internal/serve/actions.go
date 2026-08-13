package serve

import (
	"google.golang.org/protobuf/types/known/structpb"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"

	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/adr"
)

// The actions this plugin offers. None is destructive: these rules never delete
// a record, so superseding and retiring both keep the file.
const (
	ActionAdd       = "add_adr"
	ActionSupersede = "supersede_adr"
	ActionAmend     = "amend_adr"
	ActionRetire    = "retire_adr"
	ActionReindex   = "regenerate_index"
	ActionCheck     = "check_conformance"
)

func actions() []*duskv1alpha1.ActionDescriptor {
	return []*duskv1alpha1.ActionDescriptor{
		{
			Name: ActionAdd,
			Description: "Write a new decision record and open it as a pull request. " +
				"It takes the next number, and the index is rewritten in the same proposal.",
			Class: duskv1alpha1.ActionClass_ACTION_CLASS_MUTATING,

			// Reading the log is what yields the next number, so the gate that
			// makes a write prove it read something is also the allocation.
			ProofFrom:      "get",
			AppliesToKinds: []string{adr.KindLog},
			ParamsSchema:   draftSchema(nil),
			Then:           []*duskv1alpha1.Next{{Action: ActionReindex}},
		},
		{
			Name: ActionSupersede,
			Description: "Replace this decision with a new one. The new record is written, this one is " +
				"marked superseded and kept, and the index is rewritten in the same proposal.",
			Class:          duskv1alpha1.ActionClass_ACTION_CLASS_MUTATING,
			ProofFrom:      "get",
			AppliesToKinds: []string{adr.KindRecord},
			ParamsSchema:   draftSchema(supersedeOnly()),
			Then:           []*duskv1alpha1.Next{{Action: ActionReindex}},
		},
		{
			Name: ActionAmend,
			Description: "Correct this decision in place, disclosed as a dated entry at the bottom of the " +
				"file. A wholesale rewrite is a supersede instead.",
			Class:          duskv1alpha1.ActionClass_ACTION_CLASS_MUTATING,
			ProofFrom:      "get",
			AppliesToKinds: []string{adr.KindRecord},
			ParamsSchema: object(map[string]any{
				"summary": stringField("What the amendment is, in a few words. It becomes the dated heading."),
				"body":    stringField("What changed and why. A reader has to be able to weigh the correction."),
			}, "summary", "body"),
		},
		{
			Name: ActionRetire,
			Description: "Mark this decision retired, because nothing replaced it and there is nothing " +
				"left for it to govern. The file stays, so what it rejected is still on the record.",
			Class:          duskv1alpha1.ActionClass_ACTION_CLASS_MUTATING,
			ProofFrom:      "get",
			AppliesToKinds: []string{adr.KindRecord},
			ParamsSchema: object(map[string]any{
				"reason": stringField("What happened. A retired record with no explanation is a dead end."),
			}, "reason"),
			Then: []*duskv1alpha1.Next{{Action: ActionReindex}},
		},
		{
			Name: ActionReindex,
			Description: "Rewrite the index table from the records. Only the table is replaced, and a one " +
				"line summary already written for a record is kept.",
			Class:          duskv1alpha1.ActionClass_ACTION_CLASS_MUTATING,
			ProofFrom:      "get",
			AppliesToKinds: []string{adr.KindLog},
			ParamsSchema: object(map[string]any{
				"branch": stringField("Which branch to rewrite. Empty opens a new proposal of its own."),
				"summaries": map[string]any{
					"type":                 "object",
					"description":          "One line per record number, for rows the index does not have yet.",
					"additionalProperties": map[string]any{"type": "string"},
				},
			}),
		},
		{
			Name: ActionCheck,
			Description: "Report which records break the rules: no rejected options, no bad consequences, " +
				"a row the index does not have, a supersede only one side states, a gap in the numbers.",
			Class:          duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			AppliesToKinds: []string{adr.KindLog, adr.KindRecord},
		},
	}
}

// draftSchema is what writing a record takes. Bad and rejected are required
// because a decision with no downsides and nothing rejected is not one.
func draftSchema(extra map[string]any) *structpb.Struct {
	properties := map[string]any{
		"title":    stringField("The decision, stated as a sentence. It becomes the heading and the file name."),
		"summary":  stringField("One line for the index. It is what a reader skims to find this again."),
		"context":  stringField("The problem, and why it needs deciding. One sentence per line."),
		"options":  listField("Every option considered, in order. At least two, or nothing was decided."),
		"chosen":   intField("Which option won, by position in that list."),
		"decision": stringField("What was chosen and why, including the parts that are not obvious."),
		"good":     listField("What this buys."),
		"bad":      listField("What it costs. Required, because a decision with no downsides has not been thought through."),
		"rejected": listField("Why each option that lost, lost. Required, because that is what stops the argument being had again."),
		"status":   enumField("Proposed if it is up for discussion, Accepted if it is settled.", "Accepted", "Proposed"),
	}
	for name, property := range extra {
		properties[name] = property
	}

	return object(properties, "title", "summary", "context", "options", "decision", "good", "bad", "rejected")
}

// supersedeOnly is what replacing a record needs beyond writing one, and it is
// how a decision is superseded in part rather than whole.
func supersedeOnly() map[string]any {
	return map[string]any{
		"scope": stringField("Which part of the old record is replaced, such as \"the read half\". " +
			"Given, the old record stays Accepted and only that part is superseded."),
		"note": stringField("What still stands in the old record, written into its status."),
	}
}

func object(properties map[string]any, required ...string) *structpb.Struct {
	built := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		built["required"] = asAny(required)
	}

	shape, err := structpb.NewStruct(built)
	if err != nil {
		return nil
	}
	return shape
}

func stringField(about string) map[string]any {
	return map[string]any{"type": "string", "description": about}
}

func intField(about string) map[string]any {
	return map[string]any{"type": "integer", "description": about}
}

func listField(about string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": about,
		"items":       map[string]any{"type": "string"},
	}
}

func enumField(about string, options ...string) map[string]any {
	return map[string]any{"type": "string", "description": about, "enum": asAny(options)}
}

func asAny(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}
