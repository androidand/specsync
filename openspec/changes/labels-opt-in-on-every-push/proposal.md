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
- A push to an existing epic, slice or Related child no longer runs `gh label create --force`, which on `main`
  re-created a team's label definitions on every Related edit.
- Epics are recognised by specsync's leading body marker as well as the old label. A slice is found by the marker
  search, then among the native sub-issues of the change's issue the run already holds, then in the legacy
  `type:slice` list. A failed sub-issue read stops that slice rather than risk a duplicate; a parent without an
  issue URL skips the sub-issue step.
- `spinoff -kind` is accepted but has no effect: the label it derived was never applied.

## Out of scope

- Setting GitHub issue types (`issue-types`, which builds on this fix).
- Removing or changing labels on epics and slices that already exist.
- One narrow duplicate case is accepted: a slice child whose nesting failed, re-run without `-labels` before the
  search index shows it, is not found and is created again.

## Release note

Epic and slice issues get specsync's labels only with `-labels`, at creation; existing issues' labels are left alone.
