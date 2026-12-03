## ADDED Requirements

### Requirement: Epic and slice labels only under the opt-in, at creation
specsync SHALL add `specsync` and `type:epic` to a new epic, and `specsync` and `type:slice` to a new slice, only when labels are opted in with `-labels`. specsync SHALL leave the labels of an existing epic or slice issue exactly as they are, with or without `-labels`. A change push SHALL never add or remove `type:*` or `kind:*` labels or a team's own labels.

#### Scenario: New epic without opt-in
- **WHEN** specsync creates an epic or a slice without `-labels`
- **THEN** the issue gets no labels from specsync

#### Scenario: New epic with opt-in
- **WHEN** specsync creates an epic with `-labels`
- **THEN** the issue gets `specsync` and `type:epic`

#### Scenario: Existing epic or slice
- **WHEN** an epic or slice issue already exists and specsync pushes it again, with or without `-labels`
- **THEN** its labels are left as they are: none added, none removed

#### Scenario: A change sync keeps kind and type labels
- **WHEN** a change issue carries `kind:bug`, `type:epic` or `type:docs`, and specsync syncs the change with or without `-labels`
- **THEN** those labels are kept

#### Scenario: Dry run names a new issue's labels
- **WHEN** `specsync epic -dry-run` or a slice dry-run previews a new issue with `-labels`
- **THEN** it names the labels the issue would be created with

#### Scenario: Related edit keeps a child's labels
- **WHEN** specsync adds an epic to a child issue's Related list
- **THEN** the child's labels are left as they were

### Requirement: Epics and slices are found without labels
specsync SHALL identify an epic by its leading `specsync:change=epic:` body marker and find a slice through its native sub-issue relation when the legacy label is absent.

#### Scenario: Unlabelled epic
- **WHEN** an epic issue has no labels but its body starts with the epic marker
- **THEN** specsync treats it as an epic

#### Scenario: Unlabelled slice
- **WHEN** a slice issue has no `type:slice` label but is a sub-issue of its change's issue
- **THEN** specsync finds it as that change's slice, using the change's issue it already holds

#### Scenario: Failed nest is not duplicated
- **WHEN** a run created a slice child but failed to nest it, and the search index does not show the child yet
- **THEN** the next run finds the child, nests it, and creates no second child
