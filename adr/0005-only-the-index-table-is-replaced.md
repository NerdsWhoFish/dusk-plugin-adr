# 5. Regenerating the index replaces the table and nothing else

Date: 2026-08-13

## Status

Accepted

## Context and Problem Statement

The rule is that adding, superseding or retiring a record updates the index in the same change.
Encoding it means being able to produce the index, which means deciding what "the index" is.

The file is not a table.
The corpus this was built against opens with a paragraph on why the rejected alternatives are the valuable part, and closes with a section on how to write a record, how amendment works, and what makes a decision retired rather than superseded.
That prose is the most useful writing in the directory and nothing in any record reproduces it.

There is a second thing in the file that no record reproduces either, and it took a run against a real corpus to notice.
The decision column is **not** the record's title.
It is a shortened restatement somebody wrote by hand, and in that corpus sixteen of forty six rows differ from the file they point at.
A regenerator that fills the column from the title destroys sixteen pieces of editing and reports the other thirty as fine.

## Considered Options

1. **Own the whole file**, rendering it from the records and a template.
2. **Delimit the table with marker comments** and replace what is between them.
3. **Find the table and replace only its rows**, keeping every other byte.

## Decision Outcome

Chosen: **option 3**.

The file is split into what is before the table, the header and rule lines, the rows, and what is after.
Only the rows are rebuilt, and the header line is kept verbatim so a repository naming its columns differently keeps its names.

Both authored columns survive a rebuild:

- The **decision** column keeps whatever the existing row says, and takes the record's title only for a row that does not exist yet.
- The **one line** column does the same, and a caller writing a new record passes its line in.

The table is found by looking for a header row followed by a rule row, preferring the first one whose body actually lists numbered records, so a file with a legend table above the index is not mistaken for one.

There is a test for this against a real forty six row index, and it asserts byte identity: regenerating an index that is already right changes nothing at all.

## Consequences

### Good

- Editing prose in the index is safe. Somebody can write a paragraph about how to number a record and it survives every regeneration.
- It works on a repository that has never heard of this plugin, with no markers to add first.
- Hand written decision columns and one line summaries survive, which is the part a machine cannot reproduce and the part somebody spent time on.
- Regenerating a correct index is a no-op, so an action that runs when nothing changed produces nothing to commit.

### Bad

- **Table detection is a heuristic.** A file whose first numbered table is not the index gets the wrong one rewritten, and nothing warns before it happens. Markers would have made this exact.
- Row formatting is normalized, so an index whose columns are padded to align comes back unpadded, which is a whole file diff for a change of one row.
- A row whose decision column has genuinely gone stale stays stale, because keeping it is indistinguishable from respecting an edit. The check reports it and the regenerator will not fix it.
- The parser has to understand enough markdown to find a table, which is a small amount of markdown parsing living in something that otherwise treats records as text.

### Rejected because

- **Option 1** was rejected on the prose. Owning the file means deleting everything nobody put in a record, which in the corpus this was built on is the most useful writing in the directory. A template would have to grow a slot for each thing somebody wanted to say, and that is a worse editor than markdown.
- **Option 2** was rejected because it requires editing the file before the tool can be used on it, which fails the case that matters: a repository somebody wants to check today without changing anything first. It is the better mechanism for a repository that has opted in, and staying compatible with a file that has markers is a smaller change than starting with them.
