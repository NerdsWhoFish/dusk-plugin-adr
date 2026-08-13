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
| [0006](0006-nothing-here-is-destructive-or-mutating.md) | Every action is read only, and nothing composes | Nothing reaches a system and nothing deletes a record. A composition step naming a plugin scoped action cannot be resolved, so the chain is gone |
| [0007](0007-missing-input-comes-back-as-a-schema.md) | Missing input comes back as a schema, not as prose | The failure mode is a confabulated rejected option, so a refusal describes what is needed in the shape an elicitation request will carry |
| [0008](0008-relations-are-stated-once.md) | A relation is stated once, in the direction its file claims it | Dusk answers neighbours from either end, so a mirrored edge is a second source of truth. Reading keeps the two claims apart so a one sided link is visible |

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
