package serve

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"
)

// The outcomes an elicitation can end in. Dusk answers Unsupported itself when
// nobody is attached, which is a scheduled run or a step in a chain.
const (
	Accepted    = "accept"
	Declined    = "decline"
	Cancelled   = "cancel"
	Unsupported = "unsupported"
)

// MaxAsks is how many questions one invocation may put. Dusk allows four, and
// a third identical question is nagging rather than gathering.
const MaxAsks = 2

// resume is what an asking action remembers between turns, carried in the
// token Dusk returns verbatim so no half finished call is held here.
type resume struct {
	Action  string   `json:"action"`
	Turn    int      `json:"turn"`
	Fields  []string `json:"fields"`
	Outcome string   `json:"-"`
}

func (r *resume) token() string {
	encoded, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func parseResume(token string) (*resume, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, fmt.Errorf("that answer carries a token this plugin did not issue")
	}

	held := &resume{}
	if err := json.Unmarshal(decoded, held); err != nil {
		return nil, fmt.Errorf("that answer carries a token this plugin did not issue")
	}
	return held, nil
}

// answered folds an accepted elicitation back into the parameters it was asked
// for, so the rest of the action reads one map and never knows it was resumed.
func answered(action string, params map[string]any, given *duskv1alpha1.Elicited) (map[string]any, *resume, error) {
	if given == nil {
		return params, nil, nil
	}

	held, err := parseResume(given.GetToken())
	if err != nil {
		return nil, nil, err
	}
	held.Outcome = given.GetOutcome()

	if held.Outcome != Accepted {
		return params, held, nil
	}

	merged := map[string]any{}
	for name, value := range params {
		merged[name] = value
	}
	for name, value := range given.GetValues().AsMap() {
		if said, ok := value.(string); ok {
			merged[name] = supplied(action, name, said)
			continue
		}
		merged[name] = value
	}
	return merged, held, nil
}

// supplied reads one answered field back into the shape the action declares.
// A list arrives as one item per line, because a rejected option is a sentence
// and every other separator appears inside one.
func supplied(action, name, said string) any {
	property, _ := propertiesOf(action)[name].(map[string]any)
	if !listed(property) {
		return strings.TrimSpace(said)
	}
	return asAny(listOf(said))
}

// listed reports whether a property is a list. A list field declares both
// shapes it takes, so the type is a choice rather than one word (ADR-0011).
func listed(property map[string]any) bool {
	switch held := property["type"].(type) {
	case string:
		return held == "array"
	case []any:
		for _, value := range held {
			if value == "array" {
				return true
			}
		}
	}
	return false
}

// ask builds the question. Everything missing goes in one form, because the
// turn budget is four and a record wants eight fields.
func ask(action, prompt string, want *Needed, turn int) *duskv1alpha1.Elicit {
	properties := map[string]any{}
	for name, property := range want.Properties {
		properties[name] = flatten(property)
	}

	schema, err := structpb.NewStruct(map[string]any{
		"type": "object", "properties": properties, "required": asAny(want.Required),
	})
	if err != nil {
		return nil
	}

	held := &resume{Action: action, Turn: turn, Fields: want.Required}
	return &duskv1alpha1.Elicit{Prompt: prompt, Schema: schema, Token: held.token()}
}

// flatten turns a declared property into one an elicitation can carry, which is
// a primitive. An array becomes a string whose lines are its items.
func flatten(property any) any {
	held, ok := property.(map[string]any)
	if !ok {
		return map[string]any{"type": "string"}
	}
	if !listed(held) {
		return held
	}

	// A form has only the one shape, so the sentence offering both goes.
	about, _ := held["description"].(string)
	about = strings.TrimSpace(strings.Replace(about, EitherShape, "", 1))
	return map[string]any{
		"type":        "string",
		"description": strings.TrimSpace(about + " One per line."),
	}
}
