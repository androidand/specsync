# Tasks

- [x] 1.1 `workspace` exits 0 without `openspec/`; test
- [x] 1.2 A verb in a linked worktree without `openspec/` reads the main checkout's, so `next`/`park`/`pr-body` find a scratch change from the worktree `start` made; a second `start` reuses the worktree; nothing is moved; tests
- [x] 1.3 `park` and `pr-body` without a change; "no `openspec/`" judged from the repository, not the working directory; `pr-body -change` with no `openspec/` fails; tests
- [x] 1.4 `branchMatchesChange` (cmd/specsync/traceability.go, the hard-coded prefix list): all conventional types, `branch.<b>.specsyncChange` first; one shared prefix list for traceability, topology, relate, adopt and the branch linker; a change linked to another branch is not matched by name; tests
- [x] 1.5 README, `site/features.json`
- [x] 1.6 Second review: child commands (`pr open`'s body, `save -sync`, `new -yes`) forward `-openspec` only when it was passed, so they keep the main-checkout rule; the lookups stop at the repository top, so an `openspec/` in a folder above does not count; a main checkout that tracks `openspec/` is refused with a hint instead of written into; tests

## Notes

- 1.2: `ResolveSpecRoot` gains a rule after `./openspec`: when neither the working directory nor a parent holds
  `openspec/` and the main checkout (the git common dir's parent) does, that is the root (rule `main-checkout`). It
  comes before the default store. `status`, `next` and `flow` take a raw `-openspec`, so they apply the same fallback
  when the flag is not passed. The change is then matched by the `branch.<b>.specsyncChange` link `start` records or
  the branch name; status matching (`matchWorktree`) reads that link too. A worktree with its own `openspec/` (a
  repository that commits its specs) keeps using it.
- 1.2: an earlier design moved the scratch change into the worktree and left a stub; it was dropped because removing
  the worktree deleted the only copy, a stale stub blocked `start`, and the stub file broke change loading and `pull`.
- 1.3: `park` falls back to a commit-only note only where the repository has no `openspec/`; in a repository with
  specs, a branch that names no change is still refused (pass `-change`), also from a subdirectory. `pr-body` no
  longer requires `-change`: it uses the branch's change, and with none, or no `openspec/`, prints a note on stderr
  (and the `-body-file` text, if given) and exits 0. With an explicit `-change` and no `openspec/` it fails.
- 1.4: `specsync.BranchPrefixes` is `BranchTypes` plus `feature`, `bugfix` and `hotfix`, so no prefix accepted before
  (relate took `bugfix/` and `hotfix/`, traceability `feature/`) is lost. `verify` and the branch-change lookup used by
  `park`, `save` and `pr-body` skip a name match for a change linked to another branch; an issue-number match still
  counts.
- 1.6: the main-checkout rule applies only when the main checkout's `openspec/` has no tracked files (`git ls-files`),
  the scratch kind `init` makes. If it tracks one, the worktree's branch is merely behind: `ResolveSpecRoot` fails with
  "bring the default branch into this branch (merge or rebase it), or pass -openspec <dir>". `OpenspecInRepo` (used
  for the rule and for "no `openspec/`") walks from the working directory up to `git rev-parse --show-toplevel` only;
  outside git it walks to the filesystem root as before. The default-store check still uses the unbounded walk.
