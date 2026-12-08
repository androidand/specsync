# Tasks

- [x] 1.1 `pull -worktree`: `-type`, `-base`, fetch, `--no-track`, hooks after trust, launcher; one helper shared with `start`; tests incl. `ensureWorktree`
- [x] 1.2 `slice start` uses `worktrees.*` and the shared helper; tests that `start`, `pull -worktree` and `slice start` agree for the same change
- [x] 1.3 Default branch: verify `origin/HEAD` resolves, else ask the remote; used by start, pull, slice, prep, cleanup; tests
- [x] 1.4 `next`/`flow` suggestions and the skill text name `specsync start` and `specsync pr open`
- [x] 1.5 README, `site/features.json`
- [x] 1.6 Review fixes: an existing worktree is found by the start link and the older `feat/<N>` branch; a stale `origin/HEAD` the remote cannot fix makes creating commands refuse and ask for `-base`; the default base is cached per repository and remote calls never prompt and time out; `slice start` honours `worktrees.launcher` and fetches only when it creates; breaking changes in the release note; docs no longer show a hand-made `git worktree add`
- [x] 1.7 Second review: the remote-call limit holds also when ssh keeps the pipe open (`WaitDelay`), and ssh runs in batch mode unless the user set their own ssh command; `findWorktree` never takes the main checkout, and a slice is told apart by a recorded marker, not its branch name; the cache is per repository only; `pull -worktree` links the branch to the change the pull made; tests

## Notes

- 1.1: the shared helper is `StartWork` itself: `pull -worktree` and `slice start` call it, and the folder and branch
  come from `WorktreePlan`, which replaces `PullWorktreePlan`. `ensureWorktree` (and the now unused `getRepoName`) is
  removed rather than tested, since nothing calls it any more (the empty `TestEnsureWorktreeDryRun` too). Without `worktrees.path`, `pull -worktree` now uses
  start's `<dir>/<repo>-<slug>` folder instead of `<dir>/<repo>-<issue>`, and `slice start` uses
  `<dir>/<repo>-<slug>-slice-<n>`. `pull -worktree` takes the launcher from `worktrees.launcher` (no `-launcher` flag)
  and now needs `-issue`.
- 1.3: `DefaultBase` checks that the ref `origin/HEAD` names exists and otherwise asks the remote (`ls-remote
  --symref`), printing a note once. Creating commands fetch origin with `--prune` first, so a branch the remote deleted
  is detected. An `origin/HEAD` that is not set at all is still an error, as before. `pr prep` gets it through
  `CollectLocalState`; `cmd_pr.go` already calls `DefaultBase` and was not edited.
- 1.6: `findWorktree` (shared by `StartWork` and `slice start`) matches by path, branch, the `branch.<b>.specsyncChange`
  link and the older `feat/<issue>` branch; a slice matches only its own branch or folder, and slice branches never
  match the change. The remote's answer for a stale `origin/HEAD` is kept per git common dir for the run (the local check is cheap and
  not cached); fetch and
  `ls-remote` run with `GIT_TERMINAL_PROMPT=0` and a 60 s limit. A missing `origin/HEAD` (no remote) still falls back
  to HEAD.
- 1.7: `GIT_SSH_COMMAND=ssh -o BatchMode=yes` is added only when `$GIT_SSH_COMMAND`, `$GIT_SSH` and `core.sshCommand`
  are all unset. `slice start` records `branch.<b>.specsyncSlice=slice-<n>` next to the change link, and the change's
  own lookup skips branches with that marker, so a custom branch pattern cannot make a slice look like its change.
  When the git common dir cannot be read the remote's answer is not cached. When `pull -worktree` lands the issue in a
  free name (`<slug>-2`, see start-refuses-closed-issues), the branch link is updated to that change.
