## ADDED Requirements

### Requirement: Detect the repository's issue types
specsync SHALL look up the issue types a GitHub repository offers before classifying issues in it, and SHALL treat a lookup error or an empty list as "issue types unavailable".

#### Scenario: Owner offers types
- **WHEN** specsync syncs to a repository whose owner has the enabled types Task, Bug and Epic
- **THEN** it records those three as available for that repository for the rest of the run

#### Scenario: Lookup fails
- **WHEN** the issue-type query errors or returns no types
- **THEN** specsync classifies issues in that repository with labels only and continues

### Requirement: Classify with the issue type when offered
specsync SHALL set the issue type mapped to an issue's kind (epic → Epic, bug → Bug, task and follow-up → Task, or the configured override) when the repository offers it, and SHALL NOT add the matching legacy `type:*` or `kind:*` label in that case.

#### Scenario: Epic in a repository with an Epic type
- **WHEN** specsync creates an epic in a repository that offers Epic
- **THEN** the issue has type Epic and no `type:epic` label

#### Scenario: Epic in a repository without an Epic type
- **WHEN** specsync creates an epic in a repository that offers Task, Bug and Feature but not Epic, with no override
- **THEN** the issue gets the `type:epic` label and no type

#### Scenario: Setting the type is refused
- **WHEN** the repository offers the type but setting it fails
- **THEN** specsync adds the legacy label instead, prints one notice, and the sync succeeds

### Requirement: Recognise a kind by type or legacy label
specsync SHALL treat an issue as being of a kind when its issue type matches that kind's type or it carries that kind's legacy label.

#### Scenario: Legacy epic
- **WHEN** an issue has the `type:epic` label and no type
- **THEN** specsync treats it as an epic

#### Scenario: Typed epic
- **WHEN** an issue has type Epic and no labels
- **THEN** specsync treats it as an epic

### Requirement: Replace the legacy label when the type becomes available
When specsync updates an issue whose repository now offers the mapped type, it SHALL set that type and remove the redundant legacy label.

#### Scenario: Migrate on update
- **WHEN** specsync updates an epic carrying `type:epic` in a repository that now offers Epic
- **THEN** the issue gets type Epic and the `type:epic` label is removed
