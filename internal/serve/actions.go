package serve

import (
	"google.golang.org/protobuf/types/known/structpb"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"
)

// The actions this plugin offers. Every one is read only, because none of them
// reaches a system: they take text in and hand text back.
const (
	ActionValidate  = "validate"
	ActionRender    = "render"
	ActionNext      = "next_number"
	ActionReindex   = "regenerate_index"
	ActionSupersede = "supersede"
	ActionAmend     = "amend"
	ActionRetire    = "retire"
	ActionEntities  = "entities"
)

func actions() []*duskv1alpha1.ActionDescriptor {
	return []*duskv1alpha1.ActionDescriptor{
		{
			Name: ActionValidate,
			Description: "Report which records break the rules: no rejected options, no bad consequences, " +
				"a row the index does not have, a supersede only one side states, a gap in the numbers. " +
				"Pass the records; nothing is read from disk.",
			Class:        duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			ParamsSchema: object(merge(corpusProperties(), map[string]any{
				"number": intField("Check only this record, by number. Omitted checks all of them."),
			}), "records"),
		},
		{
			Name: ActionRender,
			Description: "Render a new decision as MADR text and hand it back for you to write. " +
				"It refuses without rejected options and bad consequences, and says exactly what it needs.",
			Class:        duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			ParamsSchema: object(renderProperties(), "title", "summary", "context", "options", "decision", "good", "bad", "rejected"),
		},
		{
			Name: ActionNext,
			Description: "Report the number a new record takes, given the ones in use. " +
				"Numbers are never reused, so it follows the highest rather than filling a gap.",
			Class: duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			ParamsSchema: object(merge(corpusProperties(), map[string]any{
				"numbers": numberList("The numbers already in use, if that is all you have."),
			})),
		},
		{
			Name: ActionReindex,
			Description: "Rebuild the index table from the records and hand back the whole file. " +
				"Only the table is replaced, and a one line summary already written is kept.",
			Class: duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			ParamsSchema: object(merge(corpusProperties(), map[string]any{
				"summaries": summaryMap(),
			}), "records"),
		},
		{
			Name: ActionSupersede,
			Description: "Replace a decision with a new one. Hands back both documents: the new record, " +
				"and the old one marked superseded and otherwise untouched.",
			Class: duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			ParamsSchema: object(merge(renderProperties(), map[string]any{
				"record": documentField("The record being superseded, its path and its current text."),
				"scope": stringField("Which part of it is replaced, such as \"the read half\". Given, the " +
					"old record stays Accepted and only that part is superseded."),
				"note": stringField("What still stands in the old record, written into its status."),
			}), "record", "title", "summary", "context", "options", "decision", "good", "bad", "rejected"),
		},
		{
			Name: ActionAmend,
			Description: "Correct a record in place, disclosed as a dated entry at the bottom of the file. " +
				"A wholesale rewrite is a supersede instead.",
			Class: duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			ParamsSchema: object(map[string]any{
				"record":  documentField("The record being amended, its path and its current text."),
				"summary": stringField("What the amendment is, in a few words. It becomes the dated heading."),
				"body":    proseField("What changed and why. A reader has to be able to weigh the correction."),
			}, "record", "summary", "body"),
		},
		{
			Name: ActionRetire,
			Description: "Mark a decision retired, because nothing replaced it and there is nothing left " +
				"for it to govern. The file stays, so what it rejected is still on the record.",
			Class: duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			ParamsSchema: object(map[string]any{
				"record": documentField("The record being retired, its path and its current text."),
				"reason": proseField("What happened. A dead rule with no explanation is a dead end."),
			}, "record", "reason"),
		},
		{
			Name: ActionEntities,
			Description: "Return the entities and relations to declare for these records, so they are " +
				"reviewable in Dusk while the argument stays in the repository.",
			Class: duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY,
			ParamsSchema: object(merge(corpusProperties(), map[string]any{
				"namespace": stringField("What the refs are namespaced by, usually the repository name."),
				"base_url": stringField("Where the files are read, such as " +
					"https://example.com/owner/repo/blob/main. It becomes each entity's url."),
			}), "records", "namespace"),
		},
	}
}

// corpusProperties is how a caller hands over a decision directory. It is the
// same shape everywhere, because an agent that learns it once is done.
func corpusProperties() map[string]any {
	return map[string]any{
		"records": documentList("Every record in the directory, each with its path and its text. " +
			"Only needed by what has to read a decision rather than count one."),
		"paths": listField("The file names in the directory, such as adr/0032-tarball-reads.md. " +
			"Enough on their own to take the next number and to keep an index row."),
		"index":     documentField("The index file, so its prose and its written summaries survive."),
		"directory": stringField("Where the records live. Read off the paths when not given."),
	}
}

// renderProperties is what writing a record takes. Bad and rejected are
// required, because a decision with no downsides has not been thought through.
func renderProperties() map[string]any {
	return map[string]any{
		"title":    stringField("The decision, stated as a sentence. It becomes the heading and the file name."),
		"summary":  stringField("One line for the index. It is what a reader skims to find this again."),
		"context":  proseField("The problem, and why it needs deciding. One sentence per line."),
		"options":  listField("Every option considered, in order. At least two, or nothing was decided."),
		"chosen":   intField("Which option won, by position in that list."),
		"decision": proseField("What was chosen and why, including the parts that are not obvious."),
		"good":     listField("What this buys."),
		"bad":      listField("What it costs. A decision with no downsides has not been thought through."),
		"rejected": listField("Why each option that lost, lost. Write what was actually argued, " +
			"and ask rather than inventing a reason nobody gave."),
		"status": enumField("Proposed if it is up for discussion, Accepted if it is settled.", "Accepted", "Proposed"),
		"number": intField("The number to use. Taken from the records when not given."),
		"date":   stringField("When it was decided, as YYYY-MM-DD. Today when not given."),
		"records": documentList("The records already there, so the next number can be worked out."),
		"paths": listField("The file names already there, which is all the number needs. " +
			"Cheaper than the records when nothing has to be read."),
		"directory": stringField("Where the record should live, which is where its path is built from. " +
			"Read off the other records when not given."),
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

func merge(into, extra map[string]any) map[string]any {
	for name, property := range extra {
		into[name] = property
	}
	return into
}

func stringField(about string) map[string]any {
	return map[string]any{"type": "string", "description": about}
}

// proseField is a string somebody writes paragraphs into. The format is what
// tells a form to open a box with room in it (ADR-0047 in the Dusk repository).
func proseField(about string) map[string]any {
	return map[string]any{"type": "string", "description": about, "format": "markdown"}
}

func intField(about string) map[string]any {
	return map[string]any{"type": "integer", "description": about}
}

// EitherShape is what a list field says about itself. Both shapes are read the
// same way, so the schema offers both rather than declaring the array and
// silently taking the string an elicited answer comes back as (ADR-0011).
const EitherShape = "Give an array, or one item per line."

func listField(about string) map[string]any {
	return map[string]any{
		"type": []any{"array", "string"}, "description": about + " " + EitherShape,
		"items": map[string]any{"type": "string"},
	}
}

func numberList(about string) map[string]any {
	return map[string]any{
		"type": []any{"array", "string"}, "description": about + " " + EitherShape,
		"items": map[string]any{"type": "integer"},
	}
}

func enumField(about string, options ...string) map[string]any {
	return map[string]any{"type": "string", "description": about, "enum": asAny(options)}
}

// documentField is the shape every file takes, in and out: a path and its text.
func documentField(about string) map[string]any {
	return map[string]any{
		"type": "object", "description": about,
		"properties": map[string]any{
			"path":    map[string]any{"type": "string"},
			"content": map[string]any{"type": "string", "format": "markdown"},
		},
		"required": []any{"path", "content"},
	}
}

// summaryMap is the one line each record gets in the index, keyed by number,
// for rows the index does not have yet.
func summaryMap() map[string]any {
	return map[string]any{
		"type":                 "object",
		"description":          "One line per record number, for rows the index does not have yet.",
		"additionalProperties": map[string]any{"type": "string"},
	}
}

func documentList(about string) map[string]any {
	return map[string]any{
		"type": "array", "description": about,
		"items": documentField("One file, its path and its text."),
	}
}

func asAny(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}
