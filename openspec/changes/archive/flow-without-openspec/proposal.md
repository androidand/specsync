# The flow verbs work in a repository without OpenSpec

## Why

Many repositories a person works in have no `openspec/` and no `specsync.yml`, often because the team does not use
specsync. There `start`, `park`, `pr-body` and the `workspace` hook exit 1, `gates` has nothing to run, and a scratch
spec made with `init` stays in the main checkout, so inside the worktree `start` creates, `next`, `park` and `pr` find
no change. Branches named `docs/…`, `perf/…`, `test/…`, `build/…` or `ci/…` without an issue number never match their
change, and the branch-to-change link `start` records is never read.

## What

- `workspace setup|archive` exits 0 with a note when the repository has no `openspec/`, as its help says.
- A verb run in a linked worktree that has no `openspec/` of its own reads the main checkout's (found through the git
  common dir), so a scratch change stays where `init` made it and is found from the worktree `start` created, by the
  `branch.<b>.specsyncChange` link or the branch name. Nothing is copied or moved.
- `park` without a change commits and notes in the commit only; `pr-body` says there is no change instead of failing.
  "No `openspec/`" is judged from the repository, not the working directory, so a subdirectory of a repository with
  specs never takes that path. `pr-body -change <slug>` with no `openspec/` fails: the named change is not found.
- Branch-to-change matching reads `branch.<b>.specsyncChange` first and then accepts every conventional type prefix
  (plus `feature/`, `bugfix/`, `hotfix/`) from one shared list; a change linked to another branch is not matched by
  name.

## Out of scope

Gates and other sections from the user config (#251).

## Release note

The `workspace` hook, `park` and `pr-body` no longer fail in repositories without OpenSpec, verbs run in a worktree
find a scratch change in the main checkout, and every conventional branch type matches its change.
