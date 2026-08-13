# 1. Records are written through the GitHub API, onto a branch, as a pull request

Date: 2026-08-13

## Status

Superseded by [ADR-0002](0002-the-caller-owns-every-file.md).

The reasoning about *what* a change to a decision log is still holds, and 0002 keeps it.
The mechanism does not, because it assumed Dusk can reach the repository at all.

## Context and Problem Statement

An ADR is a file in a git repository.
Dusk runs as a container on a server and does not clone anything: [ADR-0032](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0032-tarball-reads.md) downloads a tarball, reads it and throws it away, and [ADR-0004](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0004-dusk-md-convention.md) bounds what is read to what a repository opted into.
So a plugin has no working tree, and writing a file is not a thing it can simply do.

There is a second problem underneath it.
The rule this plugin exists to encode is that adding or superseding a record updates the index **in the same change**.
The contents endpoint commits one file per call, so two files is two commits, and "the same change" has to mean something bigger than a commit or the rule cannot be kept at all.

## Considered Options

1. **Operate on a local working tree named by a config field.** Simple, and useless to a hosted Dusk, which has no checkout of anything.
2. **Commit through the GitHub API, straight to the default branch.** One mechanism, no review, and two commits for what is one change.
3. **Commit through the GitHub API onto a branch, and open a pull request.** The branch is the change, so several commits are still one unit.
4. **Observe only and refuse to write.** Honest about the constraint, and fails the requirement that adding a record goes through this plugin.

## Decision Outcome

Chosen: **option 3**.

A write resolves the default branch, creates a branch, commits each file it touches onto it, and opens a pull request.
A follow-on step in the same chain commits onto the same branch, so the pull request collects them and **the pull request is the change**.

The index rule is then enforced by composition rather than remembered: `add_adr` declares `then: [regenerate_index]` and returns that step with the branch in its parameters, so the index is rewritten as part of the same approval and the same proposal.

Reads take the tarball for the same reasons [ADR-0032](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0032-tarball-reads.md) gives, gated on the commit having moved.
Measured against the corpus this was built from, a directory listing plus one call per record is 46 calls where a tarball is one, and the tarball is 432 KB of a repository that changes rarely.

Committing straight to the default branch is rejected rather than offered as a mode, because it would split one change across two commits and break the property this whole design is for.

## Consequences

### Good

- It works for a Dusk running on a server, which is where Dusk runs.
- The index rule is kept by the tool rather than by a person remembering it, and one approval covers the whole chain.
- A human reviews an ADR before it lands, which is what an ADR deserves and what [ADR-0005](https://github.com/NerdsWhoFish/dusk/blob/main/adr/0005-github-app-and-access-modes.md)'s proposal mode already exists for.
- Nothing is deleted by any path, so superseding and retiring both keep the file.

### Bad

- **Nothing reaches the catalog until a human merges.** An agent that writes a record and then reads the catalog finds nothing, which is surprising the first time and has to be said in every message the plugin returns.
- A token with contents and pull request write is a credential this plugin now holds, and holding one is a materially larger thing than not.
- A supersede is three commits on one branch, so the history is noisier than a hand written change would be.
- Reusing an existing branch makes an action rerunnable and also means a stale branch from a merged proposal gets built on.
- Two mechanisms talk to GitHub for content: a tarball for reads and the contents endpoint for writes, and a write reads the file again rather than using the tarball it just extracted.

### Rejected because

- **Option 1** was rejected because a config field naming a path on disk describes a machine Dusk is not running on. It would work only for somebody running Dusk from a checkout, which is not the deployment this is for.
- **Option 2** was rejected on the index rule rather than on safety. Two commits landing separately on the default branch is exactly the state where a record exists and the index does not mention it, which is the failure this plugin is supposed to make impossible.
- **Option 4** was rejected because it fails the requirement. Reporting that a record is malformed while refusing to write a correct one leaves the writing where it already is, which is by hand and by convention.

## Amendments

### 2026-08-13: superseded, and why the mechanism was wrong rather than the reasoning

This decision solved the problem as posed and the problem was posed wrongly.

It asked how a plugin running inside Dusk writes a file into a git repository, and every option above answers that question.
None of them survives the actual requirement, which is maintaining records in repositories Dusk has no access to at all, including work repositories behind a VPN.
No credential and no endpoint reaches those, so the whole option set was drawn from the wrong space.

[ADR-0002](0002-the-caller-owns-every-file.md) replaces the mechanism and keeps the reasoning: a decision log change is still a unit larger than one file, and the index still has to move with the record.
What changes is who moves it.
