## ADDED Requirements

### Requirement: Closed issues are not started
`specsync start <issue>` and `specsync pull -issue N` SHALL refuse an issue whose state is closed unless `-force` is
given, and SHALL create nothing when they refuse.

#### Scenario: Closed issue
- **WHEN** `start 42` runs and issue 42 is closed
- **THEN** it exits non-zero, says the issue is closed, and creates no worktree or branch

### Requirement: Branch type and slug follow the issue
Without `-type`, `start` SHALL use `fix` for an issue labelled as a bug or titled "fix …", and `slugify` SHALL fold
letters with diacritics to their base letter.

#### Scenario: Swedish title
- **WHEN** the issue title is `Översikt för företag`
- **THEN** the slug is `oversikt-for-foretag`
