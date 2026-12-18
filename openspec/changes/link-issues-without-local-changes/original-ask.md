# Link issues that have no local change

## Why

A plan usually includes issues nobody has pulled into a change: older issues, issues in another
team's repository, use cases written by someone who does not use specsync. `link` and the
`## Blocked by` / `## Blocks` sections only work from a change, so the dependency between two such
issues ("this flow is blocked by that endpoint") has to be made with `gh api …/dependencies/blocked_by`
by hand, and specsync does not know about it.

## What

- `specsync link owner/repo#A -blocked-by owner/repo#B` (and `-blocks`, `-related`) sets the native
  dependency or Related link between two tracker issues, with neither needing a local change.
- It is idempotent: an existing edge is reported, not an error.
- `overview -epic` and `topology` show these edges like the ones that come from `links.md`.

## Non-goals

- Creating a change for either issue.
