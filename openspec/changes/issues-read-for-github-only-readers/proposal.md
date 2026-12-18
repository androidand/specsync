# Issues read well for people who only use GitHub

## Why

Most people on a team read and edit issues on GitHub and never run specsync. Today a synced issue is
written for specsync users:

- **The why and what are folded away.** The proposal is rendered inside
  `<details><summary>Proposal</summary>`, so a reader opening the issue sees only a task list. The
  part that explains the work is the part they have to click to find.
- **References point at things they cannot see.** A proposal that names another change by slug
  ("Out of scope: `other-change`") is rendered as that slug, not as a link to the change's
  issue. A bare `#N` for another repository does not link either.
- **Their edits are lost.** Only checkbox state is merged back. A teammate who fixes a sentence,
  adds context or rewrites the scope on GitHub has it overwritten by the next sync, without a word.

## What

- The proposal is the issue body, unfolded. Task lists and the specsync sections follow it.
- A change slug in proposal or tasks text that has a synced issue is rendered as a link to that issue.
  A bare `#N` naming another repository is written as `owner/repo#N`.
- A sync compares the issue body with the last body it wrote. When someone else changed the text, it
  stops for that change and says so, and `specsync pull -issue N` brings their edit into the change.
  Nothing a person wrote on GitHub is overwritten without being read first.
- `lint` flags the same problems in a change before it is synced.

## Non-goals

- Two-way merging of free text. A changed body is surfaced and pulled, not merged automatically.

## Release note

Synced issues now open with the proposal, link the changes they name, and are never overwritten
over text a teammate edited on GitHub: sync stops and `specsync pull -issue N` reads the edit in.
