# Epic and slice labels respect the label opt-in

## Why

Labels on synced issues are opt-in with `-labels`. Epic and slice issues skip that check, so `specsync`, `type:epic`
and `type:slice` are added on every sync, and a label a team removed comes back on the next run.

## What Changes

- Every push path, epics and slices included, adds managed labels only with `-labels`.
- Every push manages `specsync`, `stage:*` and `priority:*`. The epic push also manages `type:epic`, and the slice
  push `type:slice`; no other push adds or removes them. `kind:*` labels and a team's own labels, such as
  `type:docs`, are never added or removed.
- `priority:*` stays outside the opt-in, as before.
- Editing a child's `## Related` list leaves the child's labels untouched.
- Epics are recognised by specsync's body marker as well as the old label. A slice is found under the change's
  issue the run already holds (its native sub-issues), then through listings that do not depend on the search
  index, so a child whose nesting failed is found and nested on the next run instead of being created twice. A
  failed sub-issue read stops that slice rather than risk a duplicate.
- `specsync epic` gets a `-labels` flag. `specsync epic -dry-run` prints the labels the push would add and remove,
  and the slice dry-run names each child's labels to add and remove (or, when it cannot read the child, that a run
  without `-labels` removes `specsync` and `type:slice`).

## Release note

Epic and slice issues get specsync's labels only with `-labels`, and labels a team removed stay removed.

### Out of scope

- Setting GitHub issue types (`issue-types`, which builds on this fix).
