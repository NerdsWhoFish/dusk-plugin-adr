# 3. A record is an entity, not a note of kind decision

Date: 2026-08-13

## Status

Accepted

## Context and Problem Statement

Dusk already has notes, and `decision` is one of the well known note kinds.
A note is a markdown body with a kind, a list of refs it attaches to, a pinned flag and a status, and [ADR-0031](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0031-notes-are-files.md) makes each one a file discovered like any other.

So the obvious question is why any of this exists.
An ADR is a markdown document that records a decision, `decision` is a note kind, and the answer looks like "write a note".

It is not, and the reasons are specific rather than aesthetic.
They have to be stated, because "just use a note" is the thing somebody proposes in six months.

## Considered Options

1. **Write records as notes of kind `decision`**, one note per decision, and drop the entity kinds.
2. **Emit both**, an entity for the graph and a note for the prose.
3. **Records are entities, and notes stay what they are.**

## Decision Outcome

Chosen: **option 3**.

Four things a record has that a note has nowhere to put:

- **A number, allocated.** A note's id is its path, chosen by whoever writes it. A record's number is allocated against every record that already exists, is never reused, and never fills a gap. Nothing about notes reads the other notes before writing one.
- **A state with a lifecycle.** A note's status is `open`, `done` or `dropped`. A record is Proposed, Accepted, Superseded or Retired, and `Retired` is not `dropped`: a dropped note is work somebody abandoned, and a retired record is a live document about a dead rule, kept precisely because what it rejected still matters.
- **Edges to other records.** `Note.refs` attaches a note to entities. It does not connect two notes. A decision graph, where superseding and amending are edges you can walk, is not expressible at all in the note schema.
- **An index that has to agree.** Nothing about notes maintains a table of contents, and the rule that adding a record updates the index in the same change has nothing to attach to.

Underneath all four is [ADR-0018](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0018-normalization-at-the-edge.md): plugins normalize and Dusk never re-derives.
As a note, every one of those facts would be a heading inside a markdown body that something downstream would have to parse.
As an entity, the number, the state and the edges are fields, which is what makes them renderable and walkable without anybody parsing prose twice.

### Where the two genuinely overlap

They do overlap, and pretending otherwise is how somebody gets confused.

"We decided to run Postgres for this service" is a decision, and it is a **note**.
It has no number, nothing supersedes it, no index lists it, and filing it under `.dusk/` next to the service is exactly right.

The test is mechanical.
If it needs a number, a row in an index, or a successor, it is a record.
Otherwise it is a note of kind `decision`, and reaching for this plugin to write one is overkill.

There is a second, sharper difference in **where they live**.
[ADR-0031](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0031-notes-are-files.md) sends a written note to the config repository by default, and says plainly that this loses locality.
A record must not do that.
Its whole value is being reviewed by the people who own the code it governs, in the repository it governs, which is [ADR-0004](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0004-dusk-md-convention.md)'s property and the reason this plugin never chooses a destination at all.

## Consequences

### Good

- The number, the state and the edges are fields, so a view renders them and `neighbors` walks them without anything parsing a heading.
- A decision graph exists. "What replaced this" and "what did this replace" are one traversal rather than a full text search.
- Records stay in the repository they govern, reviewed by the people the decision is about.
- The boundary against notes is stated, so the next person proposing option 1 has this to read first.

### Bad

- **There are now two homes for a decision, and the cheaper one is more discoverable.** `note` is a tool an agent already has; this is a plugin somebody has to install. The convention that emerges without effort is the one this decision does not reward, which is the same cost [ADR-0031](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0031-notes-are-files.md) accepted for gotchas written as prose headings.
- The declared entity carries a one line summary and the record's facts, not the argument. Somebody reading the catalog and expecting the full text of a decision has to follow the `url`, and the catalog does not make that obvious.
- Two kinds exist where a note would have been zero, and a kind is a thing every consumer of the graph now has to have an opinion about.
- Nothing keeps a declared entity in step with the file once it drifts. A record edited by hand is a stale entity until somebody runs the action again.

### Rejected because

- **Option 1** was rejected on the four properties above rather than on taste. The decisive one is the graph: superseding is the relation that makes a decision log worth reading in a catalog at all, and `Note.refs` cannot express it in any form.
- **Option 2** was rejected because a note per record buries the notes. Notes are curated knowledge and there are few of them on purpose, and forty six of them arriving at once from one directory is the accretion problem [ADR-0009](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0009-proof-tokens.md) and [ADR-0015](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0015-plugin-actions-and-events.md) both exist to prevent. It also duplicates the body into a second store that immediately starts drifting from the file.
