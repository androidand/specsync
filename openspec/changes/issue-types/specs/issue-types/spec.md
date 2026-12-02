## ADDED Requirements

### Requirement: Detect the repository's issue types
specsync SHALL look up the issue types a GitHub repository offers before classifying issues in it, and SHALL treat a lookup error or an empty list as "issue types unavailable".

#### Scenario: Owner offers types
- **WHEN** specsync syncs to a repository whose owner has the enabled types Task, Bug and Epic
- **THEN** it records those three as available for that repository for the rest of the run

#### Scenario: Lookup fails
- **WHEN** the issue-type query errors or returns no types
- **THEN** specsync sets no types in that repository and continues

### Requirement: Set only the exactly mapped issue type
specsync SHALL set the issue type mapped to an issue's kind (epic → Epic, bug → Bug, task and follow-up → Task, or the configured override) only when the repository offers a type with that name, and SHALL NOT substitute another type.

#### Scenario: Epic in a repository with an Epic type
- **WHEN** specsync creates an epic in a repository that offers Epic, without `-labels`
- **THEN** the issue has type Epic and no labels

#### Scenario: No substitute type
- **WHEN** specsync creates an epic in a repository that offers Task, Bug and Feature but not Epic, with no override
- **THEN** the issue gets no type

#### Scenario: Explicit override
- **WHEN** the repository's config maps epic → Feature and the repository offers Feature
- **THEN** specsync creates the epic with type Feature

#### Scenario: Setting the type is refused
- **WHEN** the repository offers the type but setting it fails
- **THEN** specsync prints one notice and the sync succeeds

### Requirement: Kind labels only under the label opt-in
specsync SHALL add a kind label (`type:epic`, `kind:*`) only when labels are opted in and the mapped type is not offered.

#### Scenario: No Epic type, no opt-in
- **WHEN** specsync creates an epic in a repository without an Epic type, without `-labels`
- **THEN** the issue has no type and no labels

#### Scenario: No Epic type, opted in
- **WHEN** specsync creates an epic in a repository without an Epic type, with `-labels`
- **THEN** the issue has the labels `specsync` and `type:epic`

#### Scenario: Epic type, opted in
- **WHEN** specsync creates an epic in a repository that offers Epic, with `-labels`
- **THEN** the issue has type Epic and the label `specsync`, and no `type:epic`

### Requirement: Recognise a kind by type, legacy label or marker
specsync SHALL treat an issue as being of a kind when its issue type matches that kind's type, it carries that kind's legacy label, or its body carries specsync's marker for that kind.

#### Scenario: Legacy epic
- **WHEN** an issue has the `type:epic` label and no type
- **THEN** specsync treats it as an epic

#### Scenario: Typed epic
- **WHEN** an issue has type Epic and no labels
- **THEN** specsync treats it as an epic

#### Scenario: Marker-only epic
- **WHEN** an issue has no type and no labels but its body has the `specsync:change=epic:` marker
- **THEN** specsync treats it as an epic

### Requirement: Replace the legacy label when the type becomes available
When specsync updates an issue whose repository now offers the mapped type, it SHALL set that type and remove the redundant legacy label.

#### Scenario: Migrate on update
- **WHEN** specsync updates an epic carrying `type:epic` in a repository that now offers Epic
- **THEN** the issue gets type Epic and the `type:epic` label is removed
