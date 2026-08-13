# Architecture Decision Records

Decisions are recorded as [MADR](https://adr.github.io/madr/) records: context, considered options, decision, and consequences both good and bad.

**The value is the rejected alternatives and the reasoning**, not the decision itself.
That is what stops the same argument happening again in six months.

## Index

| # | Decision | In one line |
| --- | --- | --- |
| [0001](0001-writing-through-the-github-api.md) | Records are written through the GitHub API | Superseded by 0002. The mechanism assumed Dusk can reach the repository, and the repositories this exists for cannot be reached at all |
| [0002](0002-the-caller-owns-every-file.md) | The plugin owns the rules and the caller owns the files | Supersedes 0001. Every action is a function over text, so it works in a repository Dusk has never heard of. The index guarantee is the cost |
| [0003](0003-an-adr-is-an-entity-not-a-note.md) | A record is an entity, not a note of kind decision | A number, a state with a lifecycle, edges to other records and an index, none of which notes have anywhere to put. Where the two overlap is stated |
| [0004](0004-this-plugin-emits-no-kinds.md) | This plugin emits no kinds, and the caller declares the entities | An empty `emits_kinds` is what keeps declared records out of drift, because coverage is derived from what plugins observe |
| [0005](0005-only-the-index-table-is-replaced.md) | Regenerating the index replaces the table and nothing else | The prose around it and the hand written decision column both survive. Sixteen of forty six rows are not the record's title |
| [0006](0006-nothing-here-is-destructive-or-mutating.md) | Every action is read only, and nothing composes | Nothing reaches a system and nothing deletes a record. Amended: the obstacle to composition is gone and the decision stands on cost instead |
| [0007](0007-missing-input-comes-back-as-a-schema.md) | Missing input comes back as a schema, not as prose | The failure mode is a confabulated rejected option, so a refusal describes what is needed. Amended: the mechanism arrived and 0009 solves the array half |
| [0008](0008-relations-are-stated-once.md) | A relation is stated once, in the direction its file claims it | Dusk answers neighbours from either end, so a mirrored edge is a second source of truth. Reading keeps the two claims apart so a one sided link is visible |
| [0009](0009-one-question-and-one-item-per-line.md) | Everything missing is asked in one question, and a list is one item per line | Elicitation carries primitives and four turns, and a record wants eight fields. A newline is the only separator that is not inside an item |
| [0010](0010-a-record-and-its-index-come-back-together.md) | A record and its index come back from one call | Composition works now and is still the wrong instrument: a step would carry the corpus twice and bury the documents in a nested outcome |
| [0011](0011-a-list-arrives-as-either-shape.md) | A list arrives as an array or as one item per line, and one function reads both | The plugin taught a shape through its own question and then refused it as a parameter. Being liberal is what caused that, so the schema declares both |

## Writing one

Number sequentially and never reuse a number.

Any part of a record may be amended in place, recorded in a dated `## Amendments` section at the bottom of the file saying what changed and why.
The limit is scale rather than category: a wholesale rewrite of the major sections is a **new** record that supersedes the old one, and the old one stays with its status updated.

A decision that no longer governs anything is marked **`Retired`**, with a dated entry saying what happened.
It keeps its number and its file.
A record is never deleted, because its rejected alternatives are the reason nobody should re-propose what it rejected.

Every record states its rejected options and why they lost, and its consequences honestly, including the bad ones.
One with no downsides listed has not been thought through.

Any rule a record states as load-bearing gets a test named after it:

```text
TestADR0002_TheCallerOwnsEveryFile
```

**Adding, superseding, or retiring a record updates this index in the same change.**
An index that lies is worse than no index, because it sends readers to decisions that do not exist.
