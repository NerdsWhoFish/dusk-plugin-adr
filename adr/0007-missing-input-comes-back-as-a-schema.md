# 7. Missing input comes back as a schema, not as prose

Date: 2026-08-13

## Status

Accepted. Amended, see [Amendments](#amendments).

## Context and Problem Statement

The failure mode of an agent authored decision record is not a missing section.
It is a **filled in** one.

An agent told that a record needs its rejected options writes a section called "Rejected because" and puts something plausible under it.
The something plausible is an option nobody considered, losing for a reason nobody gave.
That is worse than no record, because a rejected alternative is the part a future reader trusts most and the part nobody can check.

So the validation is the point, and what happens when validation fails decides whether it works.
An action that refuses with "rejected is required" hands the agent a hole and a strong incentive to fill it.
An action that fills in a default has already produced the confabulation itself.

There is also something coming.
Dusk is growing a way for a plugin to ask the human a question, and the shape it will carry is a schema of the fields that are needed.
Designing for that now is nearly free; retrofitting it means changing every refusal.

## Considered Options

1. **Refuse with a sentence** naming what is missing.
2. **Render the record with the section empty**, and let the check report it afterwards.
3. **Return a structured statement of what is needed**, field by field, in the shape a JSON schema carries.

## Decision Outcome

Chosen: **option 3**.

A refusal is an answer rather than an error: the invocation succeeds, `ok` is false, and the detail carries `missing`, a list of field names, and `needs`, an object with `type`, `required` and `properties`.
Each property is the same description the action's own parameter schema declares, so the type, the wording and the guidance are one thing rather than two that drift.

The message says the fields are needed **and not something to invent**, in those words, because the message is what an agent reads first.

This is deliberately the shape an elicitation request takes.
When the host can put a question in front of a person, a refusal becomes one without this plugin changing what it computes.

One constraint is worth recording now rather than discovering later.
Elicitation as specified carries a flat object of primitives, and two of the fields here are arrays of strings.
Whoever wires the two together has to either flatten an array into a single field or widen what elicitation accepts, and this plugin deliberately does not guess which: it returns its own schema, honestly typed.

## Consequences

### Good

- An agent that cannot supply a rejected option is told exactly what is wanted, in a form it can put in front of a person, rather than being left to write something.
- The refusal is machine readable, so a caller can branch on `missing` instead of matching on a sentence.
- The descriptions come from the declared schema, so the guidance an agent sees when it asks and when it fails are the same words.
- Adopting elicitation later is wiring, not redesign.

### Bad

- **A determined agent still invents one.** Nothing here can tell a genuine rejected option from a fabricated one, only an absent one from a present one. The check catches the empty case and is blind to the plausible case, which is the one that matters.
- Two of the returned properties are arrays, and the mechanism this is shaped for takes primitives, so the shape is right in spirit and not yet exactly right in fact.
- A refusal that returns `ok: false` on a successful call is a distinction some callers will miss, and they will treat it as a failure and retry it unchanged.
- The schema is duplicated into the answer, so a large refusal carries more text than the record would have.

### Rejected because

- **Option 1** was rejected because a sentence is exactly the input an agent confabulates from. It names the hole without describing what belongs in it, and the path of least resistance from there is to write something that fits.
- **Option 2** was rejected because a record with an empty section is a record that gets committed. The check would report it later, to whoever runs the check, which is not the agent that wrote it and not at the moment when the answer was known.

## Amendments

### 2026-08-13: the mechanism arrived, and the array problem is solved

This ADR designed for a way to ask that did not exist yet, and it does now.
[ADR-0046 in Dusk](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0046-plugins-can-ask.md) gives a plugin `InvokeResponse.elicit`, and this plugin is the case it names.

The bad consequence recorded above, that two of the returned properties are arrays while the mechanism carries primitives, is no longer open.
[ADR-0009](0009-one-question-and-one-item-per-line.md) resolves it: a list is asked for as a string with one item per line, and everything missing goes in one question.

The decision itself is untouched, and it is what makes the rest work.
A surface with nobody attached still gets the schema back as a refusal, which is exactly what a scheduled run and a chained step receive.
