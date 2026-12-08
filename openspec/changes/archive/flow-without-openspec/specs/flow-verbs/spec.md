## ADDED Requirements

### Requirement: No OpenSpec is not an error for the flow
In a repository without `openspec/`, the `workspace` hook, `park` and `pr-body` SHALL exit 0 and say what does not
apply instead of failing.

#### Scenario: Orca setup hook in a plain repository
- **WHEN** `specsync workspace setup` runs in a worktree of a repository without `openspec/`
- **THEN** it exits 0 and prints that there is no change to set up

### Requirement: A worktree without openspec/ reads the main checkout's
When a verb runs in a linked worktree that has no `openspec/` of its own, it SHALL resolve changes from the main
checkout's `openspec/`, so a change that exists only in a git-excluded scratch `openspec/` is found from the worktree
`start` created for it. Nothing SHALL be copied or moved. When the main checkout tracks its `openspec/`, the verb
SHALL refuse with a hint to bring the default branch in or pass `-openspec`, instead of writing into the main checkout.

#### Scenario: Park inside the new worktree
- **WHEN** a scratch change was started and `park -m x` runs inside its worktree
- **THEN** park finds the change in the main checkout and sets its stage

#### Scenario: Second start
- **WHEN** `start <slug>` runs again in the main checkout
- **THEN** it reports the existing worktree and creates nothing

#### Scenario: A subdirectory of a repository with specs
- **WHEN** `park` runs in a subdirectory of a repository that has `openspec/`
- **THEN** it does not take the no-OpenSpec path

### Requirement: Every conventional branch type matches its change
Branch-to-change matching SHALL accept every conventional commit type (and `feature`, `bugfix`, `hotfix`) as a prefix
and SHALL prefer the `branch.<name>.specsyncChange` link that `start` records. A change linked to another branch SHALL
NOT be matched by name.

#### Scenario: A docs branch
- **WHEN** the branch is `docs/update-readme` and a change `update-readme` exists
- **THEN** `save -sync`, `park` and `pr` match that change

#### Scenario: A change started on another branch
- **WHEN** `feat/12-update-readme` is linked to `update-readme` and `park` runs on `docs/update-readme`
- **THEN** park does not take `update-readme` and asks for `-change`
