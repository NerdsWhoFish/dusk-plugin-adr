# 2. The plugin owns the rules and the caller owns the files

Date: 2026-08-13

## Status

Accepted. Supersedes [ADR-0001](0001-writing-through-the-github-api.md).

## Context and Problem Statement

[ADR-0001](0001-writing-through-the-github-api.md) answered "how does a plugin running inside Dusk write a file into a git repository".
That question has answers, and this plugin does not need any of them.

The work happens in a repository, on a machine, with an agent already in it.
Some of those repositories are behind a VPN, owned by an employer, or simply not connected to Dusk in any way.
A process running in Dusk's container cannot reach them through any channel, and no credential fixes that, because the network does not exist between the two.

Meanwhile the agent asking for the record is already sitting in the repository with a filesystem.
It can read the directory, write a file, and commit, without asking anybody for permission to do so.

So the file access was never the scarce thing.
The scarce thing is the rules: sequential numbering that never reuses a number, amend in place and supersede a rewrite, retired rather than deleted, every record listing its rejected options and its bad consequences, and an index that moves with the record.
Those rules are what nobody remembers and what an agent, left alone, quietly gets wrong.

## Considered Options

1. **Keep the write path and add a local mode**, so a plugin reaches either GitHub or a directory depending on configuration.
2. **Return instructions in prose**, telling the caller what to write and letting it compose the file.
3. **Return finished documents**, so the plugin renders and validates and the caller writes.
4. **Ship the rules as a library** rather than a plugin, and let each agent import it.

## Decision Outcome

Chosen: **option 3**.

Every action is a function over text.
The caller passes the records it has, each as a path and its contents, and gets back documents to write, findings, numbers, or entity shapes.
The plugin opens no file, holds no credential, and reaches no network.

That inverts the awkward part of [ADR-0001](0001-writing-through-the-github-api.md) and keeps its reasoning.
A decision log change is still bigger than one file: superseding hands back two documents, and regenerating the index hands back a third.
The caller writes them together, which is what "in the same change" meant all along, and it is now a git commit the agent was going to make anyway rather than a branch and a pull request this plugin had to invent.

**Paths come in with the content.** A record's number and slug live in its file name, and the index links to file names, so content without a path is content whose identity has been thrown away.

**One call carries a directory.** The cap is a thousand files and four megabytes, which is two orders of magnitude above the forty six record corpus this was built against.

## Consequences

### Good

- It works in a repository Dusk has never heard of, which is most of them, and is the only shape that does.
- No credential, no token, no network, and no configuration. There is nothing to misconfigure and nothing to leak.
- Every action becomes referentially transparent, so the tests are the real thing rather than a fake standing in for GitHub.
- The caller's own commit is the unit of change, so the record and the index land together without any of this plugin's machinery.
- The rules stop depending on where the repository is hosted. A directory on a laptop and a repository behind a VPN are the same input.

### Bad

- **The plugin can no longer guarantee that the index is updated.** It can hand back both documents and refuse to pretend otherwise, but a caller that writes one and drops the other is not something this can prevent. That guarantee was the strongest thing [ADR-0001](0001-writing-through-the-github-api.md) bought and it is genuinely lost.
- Every call carries the whole directory, so the corpus crosses the wire on each action rather than being read once and cached.
- A caller has to make two calls to write one record, one for the record and one for the index, where a chained action was one.
- Nothing records that a record was written. The invocation event says a document was handed over, not that it landed.
- The plugin cannot see the result of its own advice, so a caller that writes something different from what it was given goes unnoticed.

### Rejected because

- **Option 1** was rejected because a local mode is a second implementation of the same actions with a different failure surface, and the mode that reaches GitHub is the one that cannot be used for the repositories this exists for. Two paths where one is nearly always wrong is worse than one path.
- **Option 2** was rejected because prose is exactly where the rules get lost. An agent told to "include the rejected options" writes a section named that and fills it with something plausible, which is the failure this plugin is supposed to catch rather than cause.
- **Option 4** was rejected because a library serves Go callers and the caller here is an agent. The plugin surface is what makes the rules reachable through the tools the agent already has, and [ADR-0041](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0041-plugins-reach-agents-as-actions.md) is the reason that costs no new MCP surface.
