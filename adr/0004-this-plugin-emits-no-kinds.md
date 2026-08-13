# 4. This plugin emits no kinds, and the caller declares the entities

Date: 2026-08-13

## Status

Accepted

## Context and Problem Statement

[ADR-0003](0003-an-adr-is-an-entity-not-a-note.md) makes a record an entity.
[ADR-0002](0002-the-caller-owns-every-file.md) means this plugin never reads a repository, so it has nothing to observe.

That leaves a gap.
Entities normally arrive through `Ingest`, and this plugin cannot ingest anything, because ingest means looking at a system and there is no system on the other side of it.

The other half of the gap is that `Describe` has an `emits_kinds` field, and the temptation is to fill it in with `adr` and `adr_log` because those are obviously the kinds involved.
That temptation is a trap, and the trap is worth writing down because it is silent.

Coverage in Dusk is derived from what plugins observe.
[ADR-0038](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0038-what-drift-may-say.md) makes drift speak only where something is watching, and [ADR-0045](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0045-drift-is-a-maintenance-queue.md) makes its default answer "what was declared and no longer holds".
A plugin that claims to emit a kind and never emits one is a witness that never reports, and every declared entity of that kind becomes an entity declared and nowhere to be found.

## Considered Options

1. **Declare `emits_kinds` and ingest nothing**, since the kinds are what this is about.
2. **Declare `emits_kinds` and ingest whatever a configured repository holds**, which is the write path over again in read form.
3. **Emit nothing, declare nothing, and hand the entity shapes to the caller** to declare through `declare`.

## Decision Outcome

Chosen: **option 3**.

`Describe` names no kinds, declares no config fields and declares no budget.
`Ingest` sends an empty batch and closes.

The `entities` action returns the shapes a caller should declare: a ref, a kind, a namespace, a name, a title, a one line description and attributes, plus the outbound relations that entity claims.
The caller passes them to `declare`, which writes them to the config repository, where they are catalog content like anything else and the graph works.

Two details fall out of Dusk's own contract and are worth stating rather than discovering:

- **Attribute values are strings.** The `declare` tool takes `map[string]string`. A number or a list has to be rendered before it goes in, which is why `number` is `"0032"` and `supersedes` is `"0029, 0031"`.
- **`url` is not an ordinary attribute.** An attribute named exactly `url` becomes the link at the top of an entity's page, so the record's source URL goes there and reviewing a decision log means skimming the graph and clicking through for the argument.

An empty batch rather than an error is deliberate.
A scheduled ingest that fails marks a source unhealthy, and this one would fail forever for doing exactly what it was built to do.

## Consequences

### Good

- Declared records are never reported as drift, because nothing claims to watch them. That is the whole reason for the empty list, and it is not obvious from the field name.
- The plugin has nothing to configure, so there is no credential, no budget, and no instance to get wrong.
- The entity shape is a return value, so a caller can look at it before declaring anything, and a test can assert it without a catalog.
- One plugin serves every repository, because the namespace is a parameter rather than configuration.

### Bad

- **Nothing in the catalog stays current on its own.** An entity is as fresh as the last time somebody ran the action, and a record edited by hand leaves a stale entity with no signal that it is stale. An ingester would have fixed that and cannot exist here.
- A plugin that emits nothing is a strange thing for a host built around ingestion, and anybody reading `Describe` will wonder whether it is broken.
- Relations cannot be declared through `declare` as it stands, which takes a ref, a title, a description and attributes and nothing else. The shapes carry them anyway, for a `dusk.md` file or for whenever the tool grows them, and until then the graph half of [ADR-0003](0003-an-adr-is-an-entity-not-a-note.md) needs a file rather than a tool call.
- Attributes flattened to strings lose their type on the way in, so a consumer wanting the number as a number parses it back.

### Rejected because

- **Option 1** was rejected because of what it does silently. Nothing fails, nothing warns, and a while later drift is listing every declared record as missing, which is the failure mode this project fears most: not being wrong loudly, but being wrong quietly.
- **Option 2** was rejected by [ADR-0002](0002-the-caller-owns-every-file.md). Ingesting a repository requires reaching one, and the repositories this exists for cannot be reached. Building it for the minority that can would put the interesting case on the unsupported path.
