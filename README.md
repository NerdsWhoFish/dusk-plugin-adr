# dusk-plugin-adr

Keeps [MADR](https://adr.github.io/madr/) decision records honest, for [Dusk](https://github.com/NerdsWhoFish/dusk) and for the agent writing them.

It knows the rules a decision log is kept by: numbers that are never reused, amend in place and supersede a rewrite, retired rather than deleted, every record listing its rejected options and its bad consequences, and an index that moves with the record.
It renders records that follow them, reports the ones that do not, and hands back the entities to declare so a decision log is reviewable in Dusk.

## It never touches a file

**Every action is a function over text.**
The caller passes the records it has and gets documents back to write.
This plugin opens nothing, holds no credential and reaches no network.

That is not caution, it is the only shape that works.
Records get written in whatever repository the work is happening in, and plenty of those are behind a VPN, owned by an employer, or simply not connected to Dusk at all.
A process in Dusk's container cannot reach them through any channel, while the agent asking for the record is already sitting in the repository with a filesystem.
So the file access belongs to the agent and the rules belong here ([ADR-0002](adr/0002-the-caller-owns-every-file.md)).

## Nothing here is destructive, and nothing is even mutating

Every action is `ACTION_CLASS_READ_ONLY`.
No action sets `proof_from`, none asks for confirmation, and none can damage anything.

Both halves of that are properties of the domain rather than care taken, and a reader should see them stated:

- **Nothing is destructive**, because these rules never delete a record. Superseding keeps the file with its status rewritten, and retiring keeps it with a dated entry saying what happened, precisely because the rejected alternatives are what stop the argument being had again. There was never a destructive action available to declare.
- **Nothing is mutating**, because nothing reaches a system. An invocation reads its arguments and returns a value, and running it twice is the same as running it once.

The practical effect is that there is no proof token to fetch and no approval in front of a call that computes the next free number, which is what makes this usable against a repository the catalog has never heard of ([ADR-0006](adr/0006-nothing-here-is-destructive-or-mutating.md)).

## What it does

| Action | About |
| --- | --- |
| `validate` | Reports which records break the rules, and where |
| `render` | Renders a new record as MADR text, and refuses without rejected options and bad consequences |
| `next_number` | The number a new record takes, plus any gaps below it |
| `regenerate_index` | Rebuilds the index table from the records and hands back the whole file |
| `supersede` | Hands back two documents: the new record, and the old one marked superseded and kept |
| `amend` | Hands back the record with a dated amendment and its status marked |
| `retire` | Hands back the record marked retired, still carrying everything it rejected |
| `entities` | The entities and relations to declare, so the log is reviewable in Dusk |

## How a caller passes records

Files go in and come out as a path and its contents, because a record's number and slug live in its file name and the index links to file names.

```json
{
  "records": [
    {"path": "adr/0001-git-as-source-of-truth.md", "content": "# 1. ..."},
    {"path": "adr/0002-plugin-protocol.md", "content": "# 2. ..."}
  ],
  "index": {"path": "adr/README.md", "content": "# Architecture Decision Records\n..."}
}
```

The index is optional and worth passing: it is where the hand written one line summaries live, and they cannot be recovered from anything else.

One call carries at most a thousand files and four megabytes, which is two orders of magnitude above the forty six record corpus this was built against.

## Missing input comes back as a schema

The failure mode of an agent authored record is not a missing section, it is a filled in one.
An agent told a record needs its rejected options writes the section and puts something plausible under it, and a rejected alternative nobody considered is worse than no record at all.

So a refusal describes what is needed rather than naming a hole:

```json
{
  "says": "this record cannot be written yet: bad and rejected are needed, and not something to invent",
  "missing": ["bad", "rejected"],
  "needs": {
    "type": "object",
    "required": ["bad", "rejected"],
    "properties": {
      "bad": {"type": "array", "items": {"type": "string"},
              "description": "What it costs. A decision with no downsides has not been thought through."},
      "rejected": {"type": "array", "items": {"type": "string"},
                   "description": "Why each option that lost, lost. Write what was actually argued, and ask rather than inventing a reason nobody gave."}
    }
  }
}
```

The invocation succeeds and `ok` is false: the caller is being asked for a field, not told something broke.
The shape is deliberately what an elicitation request carries, so putting the question in front of a person later is wiring rather than redesign ([ADR-0007](adr/0007-missing-input-comes-back-as-a-schema.md)).

## Reviewing a decision log in Dusk

`entities` returns the shapes to declare.
The full argument stays in the repository, and the catalog holds what makes a log skimmable: the number, the state, the date, the one line summary, and the edges between decisions.

```json
{
  "ref": "adr:example/0032",
  "kind": "adr", "namespace": "example", "name": "0032",
  "title": "Reads download a tarball, and only for repositories that opted in",
  "description": "Supersedes 0029's read half on the trigger 0029 itself named",
  "attributes": {
    "number": "0032", "state": "Accepted", "date": "2026-08-11",
    "path": "adr/0032-tarball-reads.md",
    "url": "https://example.com/owner/repo/blob/main/adr/0032-tarball-reads.md",
    "supersedes": "0029"
  },
  "relations": [{"type": "supersedes", "to": "adr:example/0029"}]
}
```

Three things about that shape are not obvious:

- **`url` is not an ordinary attribute.** Dusk renders an attribute named exactly `url` as the link at the top of the entity's page, so reviewing a log means skimming the graph and clicking through for the argument. Pass `base_url` and every entity gets one.
- **Attribute values are strings**, because Dusk's `declare` tool takes `map[string]string`. That is why the number is `"0032"` and a list is `"0029, 0031"`.
- **A relation is stated once**, in the direction the file claims it. Dusk answers neighbours from either end of an edge, so a mirrored `superseded_by` would be a second copy of one fact ([ADR-0008](adr/0008-relations-are-stated-once.md)).

`declare` does not carry relations today, so the graph half needs an entity file until it does.

## It observes nothing, and that is deliberate

`Describe` names no entity kinds, declares no configuration and declares no budget, and `Ingest` returns an empty batch.

The empty kind list is load-bearing rather than an omission.
Coverage in Dusk is derived from what plugins observe, so a plugin claiming to emit a kind and never emitting one is a witness that never reports, and every declared record would show up as an entity declared and nowhere to be found ([ADR-0004](adr/0004-this-plugin-emits-no-kinds.md)).

Having no configuration is why one instance serves every repository: the namespace is a parameter, not a setting.

## What the rules actually check

`validate` reports, per record and for the log as a whole:

- no rejected options, and no bad consequences
- no considered options, no date, or a status naming no recognisable state
- a heading whose number disagrees with the file name
- a record the index does not list, an index row pointing at no file, or a row linking to the wrong file
- a supersede or amend pointing at a record that does not exist, or one only one side of the pair states
- a number below the highest that no file claims

Two things it deliberately does not do.
It does not judge whether a rejected option is *true*, which is the failure that matters and which nothing can catch from a file.
And it treats the index's decision column as editorial rather than as a copy of the title, because in a real corpus sixteen rows of forty six are a deliberate shortening ([ADR-0005](adr/0005-only-the-index-table-is-replaced.md)).

## Building

```sh
make build   # ./bin/dusk-plugin-adr
make check   # vet + a cgo-free build + race tests, what CI runs
make live ADR_LIVE_DIRECTORY=path/to/adr   # check a real directory, read only
```

`make live` reads somebody's actual records and reports what the rules say about them, and asserts that regenerating their index would change nothing.
It writes nothing and is skipped without a directory, so `make check` never reads anybody's repository.

## License

Apache 2.0, matching Dusk.
