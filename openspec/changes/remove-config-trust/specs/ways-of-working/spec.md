## ADDED Requirements

### Requirement: No approval step for repository commands
specsync SHALL run the commands in a repository's `openspec/specsync.yml` without a trust record or
any other approval step, in every checkout and worktree of the repository.

#### Scenario: New worktree
- **WHEN** `specsync start` creates a new worktree of a repository with start hooks and gates
- **THEN** the hooks run there and `specsync gates` runs the gates without asking first

#### Scenario: Next step at the gate
- **WHEN** the work's next step is the gate
- **THEN** `next` points at `specsync gates`
