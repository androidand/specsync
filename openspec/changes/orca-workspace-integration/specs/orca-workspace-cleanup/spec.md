# orca-workspace-cleanup

## ADDED Requirements

### Requirement: Remove an Orca-managed worktree through Orca
`specsync cleanup -apply` SHALL remove a candidate worktree that Orca manages with `orca worktree rm`, without `--force`, `--delete-branch` or `--run-hooks`, and SHALL then delete the branch under its own checks. The dry run SHALL name the Orca removal.

#### Scenario: Managed workspace
- **WHEN** a candidate worktree is an Orca workspace
- **THEN** cleanup removes it with `orca worktree rm --worktree id:<id>`, with the id `orca worktree show --worktree path:<path>` returns
- **AND** deletes the local branch only if its tip is still the verified head

#### Scenario: Orca refuses
- **WHEN** Orca manages the worktree and `orca worktree rm` fails
- **THEN** cleanup reports the error and leaves the worktree and branch

### Requirement: Cleanup works without Orca
Cleanup SHALL remove the worktree with git when Orca is not installed, answers that it cannot be reached, or does not manage the worktree.

#### Scenario: Orca is closed
- **WHEN** Orca is installed but its runtime does not answer
- **THEN** cleanup removes the worktree with git and says Orca was not reachable

### Requirement: A slow Orca is not a closed one
Cleanup SHALL leave the worktree and branch in place when Orca does not answer within the time limit.

#### Scenario: Orca times out
- **WHEN** asking Orca about a candidate worktree exceeds the time limit
- **THEN** cleanup reports the error and leaves the worktree and branch
