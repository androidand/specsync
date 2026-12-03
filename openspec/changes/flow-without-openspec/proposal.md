# The flow verbs work in a repository without OpenSpec

## Why

Many repositories a person works in have no `openspec/` and no `specsync.yml`, often because the team does not use
specsync. There `start`, `park`, `pr-body` and the `workspace` hook exit 1, `gates` has nothing to run, and a scratch
spec made with `init` stays in the main checkout, so inside the worktree `start` creates, `next`, `park` and `pr` find
no change. Branches named `docs/…`, `perf/…`, `test/…`, `build/…` or `ci/…` without an issue number never match their
change, and the branch-to-change link `start` records is never read.

## What

- `workspace setup|archive` exits 0 with a note when there is no `openspec/`, as its help says.
- `start <slug>` in a repository with a scratch spec moves that change into the new worktree's scratch `openspec/`
  (still git-excluded), so later verbs find it. The worktree copy is the only live one: the main checkout keeps a
  one-line stub naming the worktree, which `next` skips and a second `start` follows to the existing worktree.
- `park` without a change commits and notes in the commit only; `pr-body` says there is no change instead of failing.
- Branch-to-change matching accepts every conventional type prefix and reads `branch.<b>.specsyncChange` first.

## Out of scope

Gates and other sections from the user config (#251).

## Release note

The `workspace` hook, `park` and `pr-body` no longer fail in repositories without OpenSpec, a scratch change follows
`start` into its worktree, and every conventional branch type matches its change.
