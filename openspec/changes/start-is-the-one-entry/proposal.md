# Start work from an issue or a new change with one command

## Why

`specsync start` is meant to be the one way to begin work, but two paths still need something else:

- **Issue first.** `start <n>` refuses until the change exists locally, so the flow is `pull -issue <n> -worktree`. That creates the worktree with the same layout but runs no start hooks, so env files, install and workspace setup are skipped unless the user remembers them.
- **Spec first.** `specsync new <title>` writes the change into the checkout you are in, usually the main checkout. `start <slug>` then creates a worktree from the default branch, which does not have the change, and the change stays behind as untracked files in the main checkout.

## What Changes

- `start <n>` with no local change for issue `n` pulls the issue's change into the new worktree, then runs the start hooks, as `start <slug>` does. `-dry-run` says it would pull.
- `start <slug>` for a change that exists only as uncommitted files in the checkout it runs from moves that folder into the new worktree, after the worktree is created and before the hooks run. Nothing is moved when the folder is tracked or partly tracked, or when the worktree already has the change; `start` says so instead.
- `pull -worktree` stays, and runs the same start hooks when it creates a worktree, so either command leaves the same worktree behind.

## Out of scope

- Creating the tracker issue (still `new -yes` or `sync`).
- Moving a change that is committed on another branch.

## Release note

`specsync start` now works from an issue number with no local change, and carries a change you just created into its new worktree.
