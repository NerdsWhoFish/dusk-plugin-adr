# 10. A record and its index come back from one call

Date: 2026-08-13

## Status

Accepted

## Context and Problem Statement

The rule this plugin exists to encode is that adding, superseding or retiring a record updates the index **in the same change**.
[ADR-0001](0001-writing-through-the-github-api.md) enforced it with composition, and [ADR-0002](0002-the-caller-owns-every-file.md) gave that up along with the write path, recording the loss as its cost.
[ADR-0006](0006-nothing-here-is-destructive-or-mutating.md) then declared no chains at all, partly on merit and partly because a composition step naming a plugin-scoped action could not be resolved by the host.

That obstacle is gone.
Dusk now inherits a step's ref only when the declaring plugin says the action applies to a kind, so a chain onto an action that applies to none resolves against the plugin that declared it.

So the question is open again, and it is a real one: the rule went from executable to remembered, and remembered rules are the reason this plugin exists.

## Considered Options

1. **Chain it.** `render` declares `then: [regenerate_index]` and returns the step, and Dusk invokes the index rebuild itself.
2. **Return it.** The same call that renders a record also returns the rebuilt index.
3. **Leave it.** The caller makes a second call, and the message reminds it to.

## Decision Outcome

Chosen: **option 2**.

`render` and `supersede` hand back the rebuilt index alongside the record, when the caller passed an index to rebuild.
The caller writes every document it was given, in one commit, which is what "the same change" meant all along.

Passing the index is what turns the feature on, because [ADR-0005](0005-only-the-index-table-is-replaced.md) keeps the prose around the table and the hand written decision column, and neither can be recovered from a file that was not supplied.
A call with no index says so in its message rather than silently doing half the job.

### Why not chain it, now that chaining works

Both actions are in the same plugin and both are pure functions over their arguments, so a chain crosses no boundary that needs crossing.
What it would cost is concrete:

- **The corpus would travel twice.** A step is a fresh invocation with no memory, so `Next.params` would have to carry every record again, plus the one just written. The whole directory is already in memory when the record is rendered.
- **The result would be nested.** A chained step's output lands inside a step outcome on the parent, so the caller would dig the index out of a nested structure rather than reading the documents it was handed.

Composition earns those costs when a step reaches a different plugin, needs its own approval, or has to be recorded as a separate event.
None of that applies to rebuilding a table from records the caller just supplied.

[ADR-0006](0006-nothing-here-is-destructive-or-mutating.md) therefore stands, with the mechanical reason removed by amendment and this one put in its place.

### A row nothing can name is refused

Rebuilding an index needs a title for every record.
An existing row supplies one, and a record just rendered supplies its own.

A record that is in the directory, absent from the index, and passed as a file name with no text has no title anywhere.
Deriving one from the file name would put a guess into a committed file, so this refuses and names the record instead.

## Consequences

### Good

- The rule is executable again. One call hands over the record and the row that lists it, so writing one without the other takes deliberate effort.
- It costs one round trip rather than two, and the corpus crosses the wire once.
- Everything to write is in one flat list of documents, so a caller loops over it and is done.
- Rebuilding is a no-op when the index is already right, so a call that changes nothing produces nothing to commit.
- The refusal to invent a row keeps a guessed title out of a file, where it would have outlived the guess.

### Bad

- **A caller that passes no index gets only the record**, and is told so in a sentence it may not read. That is the same failure as before, one step further back.
- `render` now does two things, and its name says one. Somebody looking for the index rebuild will look at `regenerate_index` first, which is still there and still works alone.
- The index is rebuilt from whatever corpus the caller assembled, so a record it forgot to include is dropped from the table. Passing a directory listing is cheap and forgetting one file is not obviously wrong.
- The rule is enforced only as far as the answer. Nothing here can make the caller write both documents, and [ADR-0002](0002-the-caller-owns-every-file.md)'s cost is unchanged.
- There are now two ways to get an index, and they can disagree if a caller passes different corpora to each.

### Rejected because

- **Option 1** was rejected on cost rather than on capability, now that it works. A chained step would carry the whole corpus a second time in its parameters and return its documents nested inside a step outcome, to reach a pure function in the same plugin. Composition is right when a step crosses into another plugin or needs its own approval, and neither is true here.
- **Option 3** was rejected because it is the state the original ask complained about. A message reminding a caller to make a second call is exactly the human memory this plugin was supposed to replace.
