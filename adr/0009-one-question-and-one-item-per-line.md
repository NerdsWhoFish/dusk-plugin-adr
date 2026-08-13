# 9. Everything missing is asked in one question, and a list is one item per line

Date: 2026-08-13

## Status

Accepted. Implements [ADR-0007](0007-missing-input-comes-back-as-a-schema.md).

## Context and Problem Statement

[ADR-0046 in Dusk](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0046-plugins-can-ask.md) gives a plugin a way to ask.
`InvokeResponse.elicit` carries a prompt, a schema and an opaque token, ends the turn, and Dusk invokes the same action again with the answer.
That ADR names this plugin as the case that forced it, so the shape of the question is this repository's problem to get right.

[ADR-0007](0007-missing-input-comes-back-as-a-schema.md) predicted one obstacle and it is now real rather than theoretical.
The contract says the schema is **flat objects of primitives only**, which is all MCP elicitation carries.
Four of the fields a record needs are lists: the options considered, the good consequences, the bad ones, and why each rejected option lost.

Two other numbers constrain the answer.
An action may ask at most **four times** before Dusk stops it, and a record wants eight fields.
And a chained step or a scheduled run is answered `unsupported`, because nobody is attached to those at all.

The failure this exists to prevent has not changed.
An agent that fills in a rejected option nobody rejected produces something that looks like history.
A mechanism that makes it easy to supply exactly one rejected option is a mechanism that produces one-item lists, which is precisely what the validator in this plugin exists to catch.

## Considered Options

1. **One item per turn.** Ask for a rejected option, then ask whether there is another.
2. **A delimited string**, splitting the answer on a comma or a semicolon.
3. **One item per line**, splitting the answer on newlines.
4. **Do not ask for lists.** Elicit the prose fields and refuse until the caller supplies the lists itself.

## Decision Outcome

Chosen: **option 3**, asked as **one question carrying every missing field**.

A list is asked for as a string whose description ends "One per line."
The answer is split on newlines, each line is trimmed, and a leading bullet or number is stripped, because somebody typing three things into a box puts a dash in front of them without being asked to.

**Newlines rather than any other separator, because an item is a sentence.**
"Option 2 was rejected on lifecycle, dependency weight, and disk" contains two commas and is one item.
Every punctuation mark that could separate items also appears inside them; a line break does not.

**One question rather than one per field, because of the budget.**
Four turns against eight possible fields makes a field-at-a-time interview impossible before it is unpleasant.
Asking once for everything missing costs one turn and leaves three, and a person answering a form sees the whole shape of what a decision record is rather than being drip fed.

That is also why option 1 loses twice.
It cannot fit, and it frames a list as "give me one, is there another", which reliably produces one.

### Two asks, not four

An invocation asks at most twice: once, and once more about whatever came back blank.

Dusk allows four and stopping at two leaves headroom, but the real reason is that a third identical question is nagging rather than gathering.
Somebody who left a field blank twice has told you something, and the answer to that is the refusal from [ADR-0007](0007-missing-input-comes-back-as-a-schema.md), not a third form.

### Every way a question can end is a different answer

- **accept** folds the values into the parameters and carries on, asking once more if something is still blank.
- **decline** is a considered no. Nothing is written and nothing is asked again.
- **cancel** is walking away. Nothing is written, and the wording says so rather than blaming the person.
- **unsupported** means nobody was attached, which is a scheduled run or a step in a chain.

`unsupported` falls back exactly to [ADR-0007](0007-missing-input-comes-back-as-a-schema.md): the same `needs` schema, returned as a refusal, saying the fields have to arrive in the call itself.
That is what makes asking an addition rather than a requirement.
An action that could only work with a human attached would fail on two of the three surfaces [ADR-0041](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0041-plugins-reach-agents-as-actions.md) promises.

The token carries which action asked, which fields it asked for, and which turn this is, so nothing half finished is held here and an answer to somebody else's question is refused rather than folded in.

## Consequences

### Good

- A list survives a contract that carries primitives, without asking Dusk to widen anything or waiting for it to.
- One turn gathers a whole record, so the four-turn budget is never the reason an interview fails.
- The person sees every field at once, which is the difference between filling in a form and being interrogated.
- A surface with nobody attached degrades to the previous contract exactly, so a chain and a schedule keep working.
- A blank answer is asked about once more, which catches the common case of somebody missing a field rather than refusing it.

### Bad

- **A paragraph typed across several lines becomes several items.** Somebody who writes one long rejection with a line break in the middle gets two bullets, and nothing here can tell that from two items. The prompt says one per line and that is the whole defence.
- The schema cannot say a field is long, so a client may render a single line box for something that wants five lines. Dusk relays a schema it does not validate, and neither side finds out until a person is looking at a cramped input.
- Stripping a leading bullet is a guess. Somebody whose item genuinely starts with a dash loses it.
- An agent can answer its own elicitation, so the guarantee that a human was asked is only as strong as the surface that put the question. This plugin cannot tell the difference, and [ADR-0046](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0046-plugins-can-ask.md) makes the same guarantee no stronger.
- Two asks is a number in a constant, chosen for the same reason four was.

### Rejected because

- **Option 1** was rejected on both counts that matter. It cannot fit the turn budget for a record with several empty lists, and asking "give me one, is there another" produces a list of one, which is the exact shape this plugin's own validator exists to report.
- **Option 2** was rejected because the separator appears inside the items. A rejected option is a sentence with commas in it, and splitting on them turns one argument into three fragments that each look like a reason.
- **Option 4** was rejected because it gives up the thing [ADR-0046](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0046-plugins-can-ask.md) was built for. The lists are precisely the fields an agent invents, so eliciting the prose and trusting the agent for the rejected options asks the human about the safe half.
