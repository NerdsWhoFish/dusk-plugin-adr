# 11. A list arrives as an array or as one item per line, and one function reads both

Date: 2026-08-13

## Status

Accepted. Implements [ADR-0009](0009-one-question-and-one-item-per-line.md).

## Context and Problem Statement

[ADR-0009](0009-one-question-and-one-item-per-line.md) decided that a list is asked for as one item per line, because MCP elicitation carries flat primitives and a rejected option is a sentence with commas inside it.
That decision is right and is not reopened here.

What it did not settle is what happens to that shape afterwards.
The four list fields are declared `array` of `string`, so a parameter must be a real JSON array, while an answer to the plugin's own question arrives as newline text and is split.
The plugin therefore teaches one shape and accepts another, and an agent that learns the shape by answering a question passes it straight back as a parameter next time.

That is what happened against a live deployment:

```text
params: {"options": "An LRU\nA read replica\nDo nothing", ...}
result: this record cannot be written yet, missing: [options]
```

The message is a lie in a way that matters.
`options` was supplied and is a non empty string, so nothing reported it absent.
It failed the separate rule that a record needs at least two options considered, because reading the list off a string produced none, and that rule reports itself as a missing field.
So the caller is told to supply what it already supplied, in the shape it was taught by this plugin, and the only signal that the shape is the problem is absent.

A wrong answer is worse than an error here.
An error names the input; this named the wrong field and invited the caller to invent an option to fill the hole, which is the failure [ADR-0007](0007-missing-input-comes-back-as-a-schema.md) exists to prevent.

## Considered Options

1. **Keep the array as the only parameter shape**, and refuse a string with a message saying which shape to send.
2. **Read both shapes wherever a list is read**, and declare both in the schema.
3. **Return an array from the elicitation instead**, so only one shape ever exists.
4. **Read both shapes and leave the schema declaring the array**, quietly.

## Decision Outcome

Chosen: **option 2**, with the reading of a list owned by one function.

`listOf` is the only place a list is turned into items.
The parameter path and the elicited answer path both call it, so the two cannot drift apart again, which is the actual fix.
Accepting the second shape is the symptom.

A list field declares `"type": ["array", "string"]` and its description ends with "Give an array, or one item per line."
The refusal a caller gets when a field is missing carries that same declared property, so the shape is stated exactly where an agent is looking when it has got the shape wrong.

**An array keeps the boundaries the caller drew.**
A string is split on newlines and an array is not, because an array is an explicit statement of where one item ends and the next begins, and splitting it would discard information the caller took the trouble to supply.
Everything else is the same for both: a blank item is dropped, and a bullet or a number typed at the start comes off.

### Being liberal is the thing that caused this

The argument against this decision is the strongest one in it, so it is worth stating plainly rather than in a consequence.

Accepting more than one shape is how two shapes come to exist, and two shapes are what produced the defect above.
A parser that quietly copes hides the disagreement instead of surfacing it, and the next reader cannot tell which shape is intended because both work.
Postel's law reads well and has a long record of turning one format into several de facto ones.

Two things answer it.

The first is that both shapes already exist in this plugin and one of them is not optional.
Elicitation carries primitives, so the newline string is forced by the contract rather than chosen, and refusing it as a parameter means the plugin teaches a shape it will not then accept.
The choice is not between one shape and two, it is between two shapes that agree and two that do not.

The second is that liberality is only dangerous while it is undeclared.
An accepted shape that the schema states, one function implements and a named test holds is a contract.
An accepted shape that only the code knows about is the drift, which is why option 4 loses.

## Consequences

### Good

- The shape an agent learns from an elicitation is a shape it can pass as a parameter, so the plugin stops contradicting itself.
- One function owns turning a value into a list, so the elicited path and the parameter path cannot answer differently.
- The schema says what is accepted, so an agent that reads it does not have to discover the second shape by failing.
- The same rules apply to both shapes, so a bullet somebody typed comes off wherever it was typed.
- `paths` and `numbers` accept text as well, for a caller that has a directory listing as lines rather than as an array.

### Bad

- **A string meant as one item with a line break in it becomes two items.** [ADR-0009](0009-one-question-and-one-item-per-line.md) recorded that for the form, where a person is told one per line; it now reaches the parameter path, where nobody is told anything and the caller is a program.
- Stripping a leading bullet now happens to array items too, so an item that genuinely starts with a dash loses it in the shape where the caller was explicit about its boundaries.
- The declared type no longer names one shape, so a reader cannot tell which is preferred, and nothing in the schema says the array is the better one to send.
- A union type is honest JSON Schema and not universally handled. Nothing in the path validates parameters today, so this costs nothing now and could cost something under a stricter consumer later.
- Every list field has twice the input space, which is twice the surface a test has to cover for the rest of the plugin's life.
- The asymmetry between the two shapes, split by line versus taken as given, is a rule somebody has to know. It is written down here and in the function, and nowhere else.

### Rejected because

- **Option 1** was rejected because the caller learned the string shape from this plugin. Refusing it punishes an agent for using what it was handed, and the refusal would have to be written, tested and read by somebody, which is more work than accepting the shape and more surface than one splitting function.
- **Option 3** was rejected because it is not available. Elicitation carries flat primitives only, which is the premise of [ADR-0009](0009-one-question-and-one-item-per-line.md), and widening that is Dusk's contract to change rather than this plugin's.
- **Option 4** was rejected because an undeclared accepted shape is exactly the state this ADR is fixing. The code would take a string, the schema would say it does not, and the next disagreement between them would be found the same way this one was, against a live deployment.
