# Tasks

- [x] 1.1 `pull -worktree`: `-type`, `-base`, fetch, `--no-track`, hooks after trust, launcher; one helper shared with `start`; tests incl. `ensureWorktree`
- [x] 1.2 `slice start` uses `worktrees.*` and the shared helper; tests that `start`, `pull -worktree` and `slice start` agree for the same change
- [x] 1.3 Default branch: verify `origin/HEAD` resolves, else ask the remote; used by start, pull, slice, prep, cleanup; tests
- [x] 1.4 `next`/`flow` suggestions and the skill text name `specsync start` and `specsync pr open`
- [x] 1.5 README, `site/features.json`

## Notes

- 1.1: the shared helper is `StartWork` itself: `pull -worktree` and `slice start` call it, and the folder and branch
  come from `WorktreePlan`, which replaces `PullWorktreePlan`. `ensureWorktree` (and the now unused `getRepoName`) is
  removed rather than tested, since nothing calls it any more. Without `worktrees.path`, `pull -worktree` now uses
  start's `<dir>/<repo>-<slug>` folder instead of `<dir>/<repo>-<issue>`, and `slice start` uses
  `<dir>/<repo>-<slug>-slice-<n>`. `pull -worktree` takes the launcher from `worktrees.launcher` (no `-launcher` flag)
  and now needs `-issue`.
- 1.3: `DefaultBase` checks that the ref `origin/HEAD` names exists and otherwise asks the remote (`ls-remote
  --symref`), printing a note once. Creating commands fetch origin with `--prune` first, so a branch the remote deleted
  is detected. An `origin/HEAD` that is not set at all is still an error, as before. `pr prep` gets it through
  `CollectLocalState`; `cmd_pr.go` already calls `DefaultBase` and was not edited.
