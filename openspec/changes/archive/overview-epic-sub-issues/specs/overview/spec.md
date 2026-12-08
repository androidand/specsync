## ADDED Requirements

### Requirement: An epic's overview lists its tracker children
`overview -epic <ref>` SHALL list one row per sub-issue and per checklist child of the epic, whether or not a local change exists, and SHALL scan only the children's repositories.

#### Scenario: An epic with sub-issues and no specsync links
- **WHEN** the epic has sub-issues in three repositories and no local change links it
- **THEN** the overview lists every sub-issue with its state and closing request

#### Scenario: One repository fails
- **WHEN** the provider returns an error for one child's repository
- **THEN** the other rows still print and the failing repository is named once as incomplete
