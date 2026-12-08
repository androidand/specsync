# Tasks

- [x] 1.1 `workspace` exits 0 without `openspec/`; test
- [x] 1.2 `start` moves a scratch change into the new worktree and leaves a stub; a second `start` reuses the worktree; `next`/`park`/`pr` find it there; tests
- [x] 1.3 `park` and `pr-body` without a change; tests
- [x] 1.4 `branchMatchesChange` (cmd/specsync/traceability.go, the hard-coded prefix list): all conventional types, `branch.<b>.specsyncChange` first; tests
- [x] 1.5 README, `site/features.json`

## Notes

- 1.2: the stub is a plain file at `openspec/changes/<slug>` holding the worktree path, so no command loads it as a
  change (`next` skips it) and `new`/`pull` see the name as taken. A second `start <slug>` follows it; `start <issue>`
  does not, since the issue link moved with the change. The move is a rename, so a worktree on another filesystem
  fails with an error instead of copying. With the Orca launcher, Orca's own setup hook runs before the move. For
  `next` to find the change inside the worktree, status matching (`matchWorktree`) also reads the
  `branch.<b>.specsyncChange` link and accepts every conventional type in `<type>/<n>-<slug>`.
- 1.3: `park` falls back to a commit-only note only where there is no `openspec/`; in a repository with specs, a branch
  that names no change is still refused (pass `-change`). `pr-body` no longer requires `-change`: it uses the branch's
  change, and with none, or no `openspec/`, prints a note on stderr (and the `-body-file` text, if given) and exits 0.
