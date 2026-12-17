## ADDED Requirements

### Requirement: Closed issues are not started
`specsync start <issue>` and `specsync pull -issue N` SHALL refuse an issue whose state is closed unless `-force` is
given, and SHALL create nothing when they refuse.

#### Scenario: Closed issue
- **WHEN** `start 42` runs and issue 42 is closed
- **THEN** it exits non-zero, says the issue is closed, and creates no worktree or branch

### Requirement: Branch type and slug follow the issue
When `-type` is not given, every command that creates a worktree SHALL use `fix` for an issue labelled as a bug or titled "fix …", and `slugify` SHALL fold
letters with diacritics to their base letter, while lookups also match the slug an identity was created with.

#### Scenario: Swedish title
- **WHEN** the issue title is `Översikt för företag`
- **THEN** the slug is `oversikt-for-foretag`

#### Scenario: Explicit type wins
- **WHEN** `start 42 -type feat` runs and issue 42 is labelled bug
- **THEN** the branch starts with `feat/`

#### Scenario: Change pulled before folding
- **WHEN** a change `versikt` is linked to issue 5, titled `Översikt`, and `pull -issue 5` runs
- **THEN** it updates `versikt` and creates no `oversikt`

#### Scenario: Branch of another type exists
- **WHEN** `feat/42-add-x` exists and issue 42 is now labelled bug
- **THEN** `start 42` resumes `feat/42-add-x`
