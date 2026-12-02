## ADDED Requirements

### Requirement: No OpenSpec is not an error for the flow
In a repository without `openspec/`, the `workspace` hook, `park` and `pr-body` SHALL exit 0 and say what does not
apply instead of failing.

#### Scenario: Orca setup hook in a plain repository
- **WHEN** `specsync workspace setup` runs in a worktree of a repository without `openspec/`
- **THEN** it exits 0 and prints that there is no change to set up

### Requirement: A scratch change follows its worktree
When `start <slug>` creates a worktree for a change that exists only in a git-excluded scratch `openspec/`, it SHALL
move that change into the new worktree's scratch `openspec/`, leaving a stub in the main checkout that points at the
worktree, so the other verbs find one live copy.

#### Scenario: Park inside the new worktree
- **WHEN** a scratch change was started and `park -m x` runs inside its worktree
- **THEN** park finds the change and sets its stage

#### Scenario: Second start
- **WHEN** `start <slug>` runs again in the main checkout after the change was moved
- **THEN** it reports the existing worktree and copies nothing

### Requirement: Every conventional branch type matches its change
Branch-to-change matching SHALL accept every conventional commit type as a prefix and SHALL prefer the
`branch.<name>.specsyncChange` link that `start` records.

#### Scenario: A docs branch
- **WHEN** the branch is `docs/update-readme` and a change `update-readme` exists
- **THEN** `save -sync`, `park` and `pr` match that change
