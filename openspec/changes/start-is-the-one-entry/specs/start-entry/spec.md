# start-entry

## ADDED Requirements

### Requirement: Start from an issue
`specsync start <n>` SHALL, when no local change is linked to issue `n`, pull the issue's change into the worktree it creates and then run the start hooks.

#### Scenario: Issue with no local change
- **WHEN** issue 7 has a change in the tracker and none locally, and `specsync start 7` runs
- **THEN** a worktree is created at the configured path with the change in it, and the start hooks run there

### Requirement: Carry a new change
`specsync start <slug>` SHALL move a change folder that is untracked in the checkout it runs from into the worktree it creates, before the start hooks run. It SHALL NOT move a folder that is tracked or partly tracked, and SHALL say why.

#### Scenario: Change made with new
- **WHEN** `specsync new` created `openspec/changes/x/` in the main checkout and `specsync start x` creates a worktree
- **THEN** `openspec/changes/x/` is in the new worktree and no longer in the main checkout

#### Scenario: Partly tracked
- **WHEN** some files of the change are tracked in the source checkout
- **THEN** nothing is moved and `start` names the tracked files

### Requirement: Pull runs the start hooks
`specsync pull -worktree` SHALL run the start hooks, under the same trust rule as `start`, when it creates a worktree.

#### Scenario: Same worktree either way
- **WHEN** `pull -issue 7 -worktree` creates a worktree
- **THEN** the start hooks have run in it, as after `start 7`
