# Epic and slice labels respect the label opt-in

## Why

Labels on synced issues are opt-in with `-labels`. Epic and slice issues skip that check, so `specsync`, `type:epic`
and `type:slice` are added on every sync, and a label a team removed comes back on the next run.

## What Changes

- Every push path, epics and slices included, adds managed labels only with `-labels`.
- Managed labels are `specsync`, `stage:*`, `priority:*` and exactly `type:epic`, `type:slice`, `kind:bug`,
  `kind:task` and `kind:followup`. A team's own labels, such as `type:docs`, are never added or removed.
- Editing a child's `## Related` list leaves the child's labels untouched.
- Epics are recognised by specsync's body marker as well as the old label. Slices are found through their native
  sub-issue relation before the label search.
- `specsync epic` gets a `-labels` flag, and `-dry-run` shows the labels a push would add.

## Release note

Epic and slice issues get specsync's labels only with `-labels`, and labels a team removed stay removed.

### Out of scope

- Setting GitHub issue types (`issue-types`, which builds on this fix).
