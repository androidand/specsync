## ADDED Requirements

### Requirement: Managed labels only under the opt-in on every push path
specsync SHALL add managed labels (`specsync`, `stage:*`, `type:*`, `kind:*`) to an issue only when labels are opted in, on every push path including epic, slice and spin-off creation.

#### Scenario: Epic without opt-in
- **WHEN** specsync creates or updates an epic without `-labels`
- **THEN** the issue gets no `specsync` or `type:epic` label

#### Scenario: Removed label stays removed
- **WHEN** someone removed `type:slice` from a slice and specsync syncs again without `-labels`
- **THEN** the label is not added back

#### Scenario: Opted in
- **WHEN** specsync creates an epic with `-labels`
- **THEN** the issue gets `specsync` and `type:epic` as today

### Requirement: Epics and slices are found without labels
specsync SHALL identify an epic by its `specsync:change=epic:` body marker and find a slice through its native sub-issue relation when the legacy label is absent.

#### Scenario: Unlabelled epic
- **WHEN** an epic issue has no labels but carries the epic marker
- **THEN** specsync treats it as an epic

#### Scenario: Unlabelled slice
- **WHEN** a slice issue has no `type:slice` label but is a sub-issue of its change's issue
- **THEN** specsync finds it as that change's slice
