# fix: Blocked-by links become GitHub dependencies again

## Why

`## Blocked by` and `## Blocks` in `links.md` sync without creating any GitHub dependency, and `sync` still reports
the issue as updated. GitHub's `AddBlockedByInput` takes `blockingIssueId` and rejects `blockedById`, and
`issueDependenciesSummary.blockedBy` / `blocking` are counts, so the read fails before any mutation runs. `sync`
discards the dependency error. Tools that read native blocked-by relations miss every dependency specsync was given.

## What

- `addBlockedBy` and `removeBlockedBy` send `issueId` and `blockingIssueId`, both GraphQL node ids. This also repairs
  the blocked-by edges between slices (`sync -slices`).
- Dependencies are read from `Issue.blockedBy` and `Issue.blocking`.
- `DepSync` resolves node ids for both ends of an edge, including the inverse edge for `## Blocks`, instead of passing
  the issue number.
- An edge where this issue blocks another is not read as this issue being blocked by it.
- `sync` prints the edges it added, removed or found only on GitHub and each failure, and exits non-zero like slice
  failures; the issue push itself still succeeds. `-dry-run` lists the `links.md` edges without reading GitHub.

## Out of scope

Removing a `## Blocks` inverse edge when the entry is removed locally; pulling GitHub-only edges into `links.md`.

## Release note

`## Blocked by` and `## Blocks` in `links.md` create GitHub issue dependencies again, and `sync` reports each edge it
sets or fails to set, exiting non-zero on a failure.
