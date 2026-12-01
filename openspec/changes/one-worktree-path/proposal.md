# Every command that makes a worktree uses the configured layout

## Why

`start` follows `worktrees.dir`, `branch` and `path`. `pull -worktree` follows the path but always names the branch
`feat/…`, bases on the current HEAD instead of the default branch, sets an upstream, and runs no hooks. `slice start`
ignores the configuration and uses its own folder and branch names. `next` and the skill still suggest a hand-made
`git worktree add`. A user who configured one layout gets three.

## What

- `pull -worktree` takes `-type` and `-base`, bases on `origin/<default>` after a fetch, creates the branch without an
  upstream, and runs `worktrees.hooks` and the launcher the same way `start` does.
- `slice start` names the folder and branch from `worktrees.*` (the slice suffix goes into `{slug}`), creates the branch
  without an upstream, and runs the hooks.
- `next`, `flow` and the skill suggest `specsync start` and `specsync pr open` instead of git and gh commands.
- A stale `origin/HEAD` (pointing at a branch the remote no longer has) is detected; the default branch comes from the
  remote instead.

## Out of scope

New placeholders; launching agents.

## Release note

`pull -worktree` and `slice start` now use the configured worktree layout, branch type and hooks, like `start`.
