## ADDED Requirements

### Requirement: One worktree layout for every creating command
`start`, `pull -worktree` and `slice start` SHALL compute the worktree path and branch from the same `worktrees.*`
configuration, SHALL base a new branch on the remote default branch after a fetch unless `-base` is given, SHALL create
it without an upstream, and SHALL run the configured start hooks.

#### Scenario: Three commands, one change
- **WHEN** `start`, `pull -issue N -worktree` and `slice start 1` are dry-run for the same change, with or without `-type`
  (type inference from the issue is one shared step)
- **THEN** they report the same folder pattern and branch pattern

#### Scenario: Branch type for a pull
- **WHEN** `pull -issue N -worktree -type fix` runs
- **THEN** the branch starts with `fix/`

### Requirement: A stale default-branch pointer is not trusted
The commands that create a branch (`start`, `pull -worktree`, `slice start`) SHALL fetch origin with pruning first, and
every command that resolves the default branch SHALL detect a local `origin/HEAD` naming a branch that does not exist
locally and SHALL use the remote's default branch instead, saying so once per run. When the remote cannot be asked, a
creating command SHALL refuse and ask for `-base` instead of basing on the current HEAD.

#### Scenario: Pointer to a deleted branch
- **WHEN** `origin/HEAD` points at a deleted branch and the remote's HEAD is `main`
- **THEN** `start` bases on `origin/main` and prints that the local pointer was stale

#### Scenario: Re-running an older pull
- **WHEN** an older `pull -issue 9 -worktree` made a worktree on `feat/9` and it runs again
- **THEN** it reuses that worktree and creates no second one
