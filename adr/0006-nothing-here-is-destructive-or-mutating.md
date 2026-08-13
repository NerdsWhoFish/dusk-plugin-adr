# 6. Every action is read only, and nothing composes

Date: 2026-08-13

## Status

Accepted. Amended, see [Amendments](#amendments).

## Context and Problem Statement

An action declares a class, and the class is what decides whether a human is asked.
Getting it wrong is the single most damaging mistake available to a plugin author, so the class of every action here needs an argument rather than a default.

Two things make this plugin's answer unusual.

The first is the domain.
These rules never delete a record: superseding keeps the file with its status rewritten, and retiring keeps it with a dated entry saying what happened, precisely because the rejected alternatives are what stop the argument being had again.
So there was never a destructive action available to declare, whatever the mechanism.

The second is [ADR-0002](0002-the-caller-owns-every-file.md).
Once the caller owns every file, nothing here reaches a system at all, so there is nothing to mutate either.

That raises a question the original design answered differently.
The index rule was going to be enforced by composition: adding a record would declare `then: [regenerate_index]`, so the index moved with the record because the tool said so.

## Considered Options

1. **Class the writing actions as mutating anyway**, on the grounds that their output is meant to become a file.
2. **Declare everything read only, and keep the composition chain** for the index.
3. **Declare everything read only, and drop composition.**

## Decision Outcome

Chosen: **option 3**.

Every action is `ACTION_CLASS_READ_ONLY`, no action sets `proof_from`, and no action declares `then`.

Read only is the honest class because it is literally true: an invocation reads its arguments and returns a value, and running it twice is the same as running it once.
It also has consequences worth naming, because they are what make this usable at all.
There is no proof token to fetch, so nothing has to be read out of a catalog that has never heard of this repository, and there is no approval prompt in front of a call that computes the next free number.

Dropping composition is not a preference, it is a constraint discovered by reading the host.
When Dusk runs a step it builds a request carrying the step's ref, its action and its parameters, and **no plugin id**.
A step with no ref resolves as plugin scoped, and plugin scoped resolution requires a plugin id, so it fails.
A step therefore has to name a catalog entity, and these actions deliberately apply to no kind, because the repository they are about may not be in the catalog at all.

So a chain is unreachable here by construction, and declaring one would be decoration that fails at the first step.

The index rule survives as a weaker thing, stated plainly rather than pretended away.
Superseding hands back both documents in one answer, and every message that hands back a record says the index is the next call.
That is a prompt rather than a guarantee, and [ADR-0002](0002-the-caller-owns-every-file.md) records losing the guarantee as its cost.

## Consequences

### Good

- Nothing can be damaged by any call, which is a property of the domain and not of care taken. A reader should be told that, because "read only" usually means "we were careful".
- No proof token means no read against a catalog that has nothing to say about the repository in question, which is the case this plugin exists for.
- No approval friction in front of an action that is a calculation, so an agent can validate a directory as freely as it greps one.
- Nothing declared can fail: an action set with no chains has no step that resolves at run time and no ordering to get wrong.

### Bad

- **The index rule is now a convention again.** The mechanism that would have enforced it is gone, and a caller that writes the record and skips the index produces exactly the state this plugin was built to prevent. [ADR-0010](0010-a-record-and-its-index-come-back-together.md) later recovered most of this without a chain.
- An agent reading `Describe` sees no chain and no clue that the index call is expected, so the prompting lives in the message text rather than in the contract.
- `ACTION_CLASS_READ_ONLY` on an action whose whole purpose is to produce a file somebody will commit is technically exact and reads as understated. Somebody will assume it is a lookup.
- Every action being read only means the class carries no information here, so the safety mechanism that class exists for is doing nothing for this plugin.

### Rejected because

- **Option 1** was rejected because it lies about what happens. Mutating means something recoverable changed, and nothing changed at all. Overstating a class trains people to ignore the class, which is worse than any friction it buys.
- **Option 2** was rejected on the host's own mechanics rather than on preference. A returned step naming a plugin scoped action cannot be resolved, so the chain would be refused at run time with a message about a missing plugin id, and a declared chain that never runs is worse than none.

## Amendments

### 2026-08-13: the obstacle to composition is gone, and the decision stands

Option 2 above was rejected on a mechanical fact, and that fact is no longer true.

Dusk used to give a composition step the parent invocation's ref whenever the step named none, so a step naming an action that applies to no kind was looked up against an entity and refused for want of a plugin id.
It now inherits the parent's ref only when the declaring plugin says the action applies to a kind, so a chain onto an action like these resolves against the plugin that declared it.

**The decision is unchanged and the reasoning for it is not.**
A chain here would carry the whole corpus a second time in its step parameters and return its documents nested inside a step outcome, to reach a pure function in the same plugin.
[ADR-0010](0010-a-record-and-its-index-come-back-together.md) records that argument and the alternative it chose instead, which is returning the rebuilt index from the same call.

What this ADR now rests on is that composition is the wrong instrument for these actions, rather than an unavailable one.
The paragraph above is left as written, because it was true when it was written and the correction is what this section is for.
