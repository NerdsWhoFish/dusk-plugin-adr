# 8. A relation is stated once, in the direction its file claims it

Date: 2026-08-13

## Status

Accepted

## Context and Problem Statement

Superseding has two ends.
The successor's status says it supersedes something, and the replaced record's status says it is superseded by something.
In a healthy corpus both are written, and each is a claim made by a different file.

That leaves two questions that look like one.

The first is what the graph should hold.
Emitting `supersedes` from the successor and `superseded_by` from the replaced record gives two edges describing one fact.

The second is what a check can still see.
If the two ends are merged into one field while reading, a record that claims to supersede something the other file has never heard of becomes indistinguishable from a correct pair, because the merge made them agree.

## Considered Options

1. **Emit both directions**, `supersedes` and `superseded_by`, and derive whichever end is missing.
2. **Emit one direction, deriving it from either end**, and keep the two claims separate while reading.
3. **Emit only what the successor says**, and ignore a record that claims to be superseded by something.

## Decision Outcome

Chosen: **option 2**.

One edge exists per fact, `supersedes`, pointing from the successor to the record it replaced.
It is emitted if **either** file claims it, deduplicated, so a corpus where only one end was written still has a walkable graph.

Emitting the reverse edge as well buys nothing, because Dusk answers neighbours with every relation that has the entity at **either** end.
A single directed edge is already reachable from both records, and a mirrored edge is a second copy of a fact that can disagree with the first.

Reading keeps the two claims apart.
`Supersedes` and `SupersededBy` on a record are what that record's own status says and nothing else, which is what lets the check report a link only one side states.
The merged view is a question asked of the whole log rather than a field filled in behind the reader's back, and it is what the entity's `superseded_by` attribute shows, because somebody reading a decision wants to know it was replaced without caring which file said so.

Amending goes the same way, with one asymmetry: the corpus states amendment only on the amending record, so `amended_by` is derived and there is nothing to compare it against.

Against a real forty six record corpus this check found one supersede stated by only one side.

## Consequences

### Good

- One fact is one edge, so nothing can be half updated into disagreeing with itself.
- A supersede written at only one end still appears in the graph, and is still reported as a problem.
- The check can see a one sided link at all, which it could not if reading merged the ends.
- A reader of an entity sees `superseded_by` regardless of which file stated it.

### Bad

- **`superseded_by` is an attribute rather than an edge**, so walking backwards is a `neighbors` call whose result has to be read in the right direction. Somebody expecting a reverse edge will not find one.
- Declared and derived look the same to anybody reading the attributes, and only the check knows the difference, which is a distinction living in one place rather than in the data.
- A dangling reference is dropped from the graph and reported instead, so an edge to a record that has not been written yet simply is not there.
- The rule is not symmetric between superseding and amending, and the asymmetry is a fact about the corpus rather than a principle, which will read as an oversight.

### Rejected because

- **Option 1** was rejected because Dusk already traverses an edge from both ends, so the second edge adds no reachability and adds a copy that can rot. Two rows describing one relation is the same mistake as a denormalized column kept in sync by hope.
- **Option 3** was rejected because it loses real edges. A corpus where the replaced record was updated and the successor's status was not is common enough to have been found on the first real run, and dropping those makes the graph quietly incomplete rather than visibly wrong.
