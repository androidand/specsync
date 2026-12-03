# Epic and slice labels respect the label opt-in

## Why

Labels on synced issues are opt-in with `-labels`. Epic and slice issues skip that check, so `specsync`, `type:epic`
and `type:slice` are added on every sync, and a label a team removed comes back on the next run.

## What Changes

- A new epic or slice gets `specsync` and `type:epic` / `type:slice` only with `-labels`. Labels are set when the
  issue is created: a later run, with or without `-labels`, leaves an existing epic's or slice's labels as they are.
- `specsync epic` gets a `-labels` flag, and `specsync epic -dry-run` prints the labels a new epic would get.
  The slice dry-run names the labels a new child gets with `-labels`.
- Change pushes keep their label behaviour: `specsync`, `stage:*` and `priority:*` are reconciled; `type:*`,
  `kind:*` and a team's own labels are never added or removed.
- Editing a child's `## Related` list leaves the child's labels untouched.
- Epics are recognised by specsync's leading body marker as well as the old label. A slice is found under the
  change's issue the run already holds (its native sub-issues), then through listings that do not depend on the
  search index, so a child whose nesting failed is found and nested on the next run instead of being created twice.
  A failed sub-issue read stops that slice rather than risk a duplicate.

## Out of scope

- Setting GitHub issue types (`issue-types`, which builds on this fix).
- Removing or changing labels on epics and slices that already exist.

## Release note

Epic and slice issues get specsync's labels only with `-labels`, at creation; existing issues' labels are left alone.
