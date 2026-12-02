# Fix epic and slice issues getting labels without opt-in

## Why

Labels on synced issues are opt-in (`-labels`, `ManagedLabels`). Epic and slice
issues ignore that: `desiredLabels()` returns a caller's `item.Labels` unchanged
before it checks the opt-in, and epic creation always passes `specsync,
type:epic`, slice creation `specsync, type:slice`. So those labels are added on
every sync, and a label a team removed comes back on the next run.

## What Changes

- `desiredLabels()` applies the opt-in to every label it returns, including those
  a caller asks to add: without `ManagedLabels` an item gets no managed labels
  (`specsync`, `stage:*`, and the exact kind labels `type:epic`, `type:slice`,
  `kind:bug`, `kind:task`, `kind:followup`). Only those exact names count as
  managed, so a team's own `type:feature` or `type:docs` is never removed. A
  caller that only preserves an issue's labels (the Related edit on a child)
  leaves them untouched.
- Epic and slice creation pass their labels through that gate instead of around
  it.
- Readers that depend on these labels keep working without them: epic detection
  also accepts specsync's `specsync:change=epic:` body marker, and slices are
  found through their native sub-issue relation before the `type:slice` label
  search.
- A test asserts that no push path (change, epic, slice, spin-off) adds a label
  without `-labels`.

## Release note

Epic and slice issues no longer get `specsync` / `type:*` labels unless labels
are turned on with `-labels`, and removed labels stay removed.

### Out of scope
- Setting GitHub issue types (`issue-types`, which builds on this fix).
