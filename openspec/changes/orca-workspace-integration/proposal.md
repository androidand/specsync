# Close a finished Orca workspace through Orca during cleanup

## Why

`specsync` creates worktrees through Orca (`start` and `slice` with
`worktrees.launcher: orca`), but `cleanup -apply` removes them with
`git worktree remove`. Orca is never told, so the workspace's terminals and
agent sessions keep running in a folder that no longer exists.

## What Changes

- `cleanup -apply` removes a worktree that Orca manages with
  `orca worktree rm`, which stops its terminals and removes the workspace.
- No `--force`, `--delete-branch` or `--run-hooks`: cleanup keeps its own
  checks, deletes the branch itself, and still never touches the tracker.
- A worktree Orca does not know, or an Orca that cannot be reached, is removed
  with git as before.
- An Orca that does not answer in time may manage the worktree, so cleanup
  leaves it and reports that.
- When Orca manages the worktree and refuses to remove it, cleanup reports the
  error and leaves the worktree and branch.
- The dry run says which worktrees are removed through Orca.

## Non-Goals

Already provided, so not rebuilt:

- Orca launch and binary lookup: `worktrees.launcher`, `start -launcher` (#228).
- Workspace lifecycle hooks: `workspace setup` and `archive` (#202).
- Correlation by change and slice: recorded branch links and slice bindings;
  `status -json` reports the change, slice, branch, worktree and issue.
- Board status on the workspace: #305.

Not planned here:

- A runtime adapter interface; there is one orchestrator to serve.
- `SPECSYNC_*` variables in Orca terminals: `orca worktree create` cannot set them.
- A provider in Orca's Tasks panel, or a Jira shim.
- An Orca plugin panel. It needs its own change.

## Impact

`cleanup.go`, `cmd/specsync/cmd_cleanup.go`; README, `site/features.json`.

## Release note

`specsync cleanup` removes an Orca workspace through Orca, so its terminals stop with it.
