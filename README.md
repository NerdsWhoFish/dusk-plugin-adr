# dusk-plugin-adr

Keeps [MADR](https://adr.github.io/madr/) decision records honest, for [Dusk](https://github.com/NerdsWhoFish/dusk) and for the agent writing them.

It knows the rules a decision log is kept by: numbers that are never reused, amend in place and supersede a rewrite, retired rather than deleted, every record listing its rejected options and its bad consequences, and an index that moves with the record.
It renders records that follow them, refuses the ones that do not, and hands back the entities to declare so a decision log is reviewable in Dusk.

## The whole workflow

You are in a repository, mid task, and something has just been decided.

```text
agent: lists adr/          ->  ["adr/0001-....md", "adr/0002-....md"]
agent: reads adr/README.md ->  the index
agent: invoke render       ->  { paths, index, title, summary, context, options, decision, good, bad, rejected }
plugin: asks the human for whatever is missing
agent: writes both documents it was handed, and commits
```

One call. The record and the rebuilt index come back together, so they land in one commit and the index rule is kept by the tool rather than by somebody remembering it ([ADR-0010](adr/0010-a-record-and-its-index-come-back-together.md)).

**Reading every record is not required.** `render` needs the file names to take the next number and the index to rebuild it, and nothing else. Passing a directory listing costs two reads rather than forty six.

Later, `entities` turns that directory into things to `declare`, and the decisions are reviewable in Dusk while the argument stays in the repository.

## It never touches a file

**Every action is a function over text.**
The caller passes what it has and gets documents back to write.
This plugin opens nothing, holds no credential and reaches no network.

That is not caution, it is the only shape that works.
Records get written in whatever repository the work is happening in, and plenty of those are behind a VPN, owned by an employer, or simply not connected to Dusk at all.
A process in Dusk's container cannot reach them through any channel, while the agent asking for the record is already sitting in the repository with a filesystem.
So the file access belongs to the agent and the rules belong here ([ADR-0002](adr/0002-the-caller-owns-every-file.md)).

## Nothing here is destructive, and nothing is even mutating

Every action is `ACTION_CLASS_READ_ONLY`.
No action sets `proof_from`, none asks for confirmation, and none can damage anything.

Both halves of that are properties of the domain rather than care taken:

- **Nothing is destructive**, because these rules never delete a record. Superseding keeps the file with its status rewritten, and retiring keeps it with a dated entry saying what happened, precisely because the rejected alternatives are what stop the argument being had again.
- **Nothing is mutating**, because nothing reaches a system. An invocation reads its arguments and returns a value.

The practical effect is that there is no proof token to fetch and no approval in front of a call that computes the next free number, which is what makes this usable against a repository the catalog has never heard of ([ADR-0006](adr/0006-nothing-here-is-destructive-or-mutating.md)).

## What it does

| Action | About | Needs |
| --- | --- | --- |
| `render` | A new record as MADR text, plus the rebuilt index | `paths` and `index` |
| `supersede` | Three documents: the new record, the old one marked superseded and kept, and the index | the record's text, `paths`, `index` |
| `amend` | The record with a dated amendment and its status marked | the record's text |
| `retire` | The record marked retired, still carrying everything it rejected | the record's text |
| `regenerate_index` | The index table rebuilt from the records | `paths` and `index` |
| `validate` | Which records break the rules, and where | every record's text |
| `next_number` | The number a new record takes, plus any gaps below it | `paths` or `numbers` |
| `entities` | The entities and relations to declare | every record's text |

## How a caller hands over a directory

A record is a path and its contents, because its number and slug live in its file name and the index links to file names.

```json
{
  "paths": ["adr/0001-git-as-source-of-truth.md", "adr/0002-plugin-protocol.md"],
  "index": {"path": "adr/README.md", "content": "# Architecture Decision Records\n..."}
}
```

`paths` is a directory listing and is enough to take a number and to keep an index row.
`records`, a list of `{path, content}`, is the same thing with the text, and is only needed by what has to read a decision rather than count one.
Anything that needs the text and is given only a name says so and names the record.

One call carries at most a thousand files and four megabytes, which is two orders of magnitude above the forty six record corpus this was built against.

## It asks rather than letting an agent invent

The failure mode of an agent authored record is not a missing section, it is a filled in one.
An agent told a record needs its rejected options writes the section and puts something plausible under it, and a rejected alternative nobody considered is worse than no record at all.

So when a judgement is missing, the action returns a question instead of an answer, and Dusk puts it to whoever invoked it ([ADR-0046](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0046-plugins-can-ask.md)).

**Everything missing goes in one question.** The turn budget is four and a record wants eight fields, so asking one at a time cannot fit and would frame a list as "give me one, is there another", which reliably produces one.

**A list is asked for as one item per line.** Elicitation carries flat primitives, so the four list fields arrive as strings and are split on newlines. Commas and semicolons are not separators here: a rejected option is a sentence and they appear inside it. A bullet or a number somebody typed at the start of a line is stripped ([ADR-0009](adr/0009-one-question-and-one-item-per-line.md)).

**That is also a shape a parameter may take.** `options`, `good`, `bad` and `rejected` are read the same way whether they arrive as a JSON array or as one item per line, because an agent that learns the shape by answering the question passes it straight back next time.
One function reads both, and an array keeps the boundaries the caller drew rather than being split again ([ADR-0011](adr/0011-a-list-arrives-as-either-shape.md)).

Every way a question can end is a different answer:

| Outcome | What happens |
| --- | --- |
| `accept` | The values are folded in. Anything still blank is asked about once more, and then given up on |
| `decline` | A considered no. Nothing is written, and it is not asked again |
| `cancel` | Walking away. Nothing is written |
| `unsupported` | Nobody was attached, which is a scheduled run or a chained step. The schema comes back as a refusal, so the fields have to arrive in the call itself |

That last row is why asking is an addition rather than a requirement: with nobody to ask, the action behaves exactly as it did before it could.

A refusal is an answer rather than an error. The invocation succeeds, `ok` is false, and the detail carries `missing` and `needs`:

```json
{
  "says": "this record cannot be written yet: nobody was attached to answer, so bad and rejected are needed in the call itself",
  "missing": ["bad", "rejected"],
  "needs": {
    "type": "object",
    "required": ["bad", "rejected"],
    "properties": {
      "bad": {"type": ["array", "string"], "items": {"type": "string"},
              "description": "What it costs. A decision with no downsides has not been thought through. Give an array, or one item per line."}
    }
  }
}
```

A preview never asks. It reports what it would want instead, so a dry run of an asking action shows the question without putting it.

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

`ref`, `title`, `description` and `attributes` go straight into Dusk's `declare` tool.
Add the `proof` token from the read that found it, and `repository` when creating.

Three things about that shape are not obvious:

- **`url` is not an ordinary attribute.** Dusk renders an attribute named exactly `url` as the link at the top of the entity's page, so reviewing a log means skimming the graph and clicking through for the argument. Pass `base_url` and every entity gets one.
- **Attribute values are strings**, because `declare` takes `map[string]string`. That is why the number is `"0032"` and a list is `"0029, 0031"`.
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

Three things it deliberately does not do.
It does not judge whether a rejected option is *true*, which is the failure that matters and which nothing can catch from a file.
It treats the index's decision column as editorial rather than as a copy of the title, because in a real corpus sixteen rows of forty six are a deliberate shortening ([ADR-0005](adr/0005-only-the-index-table-is-replaced.md)).
And it says nothing about a record passed as a file name with no text, because a record nobody read is not a malformed one.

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
