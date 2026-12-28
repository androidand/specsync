# orca-status-projection

## ADDED Requirements

### Requirement: Project the stage onto the workspace board
When `orca.status` is `project`, specsync SHALL set the Orca workspace status that the stage map gives for a change's stage, after `set-stage`, `workspace setup` or `workspace archive` writes that stage. It SHALL do so only when the stage is written, not on other commands.

#### Scenario: Stage moves to review
- **WHEN** `specsync set-stage in-review` runs in an Orca workspace with `orca.status: project`
- **THEN** the workspace's status becomes `in-review`

#### Scenario: A person moved the card
- **WHEN** a person drags the card to `todo` and no stage change follows
- **THEN** specsync does not move it back

#### Scenario: Projection is off
- **WHEN** `orca.status` is unset
- **THEN** no Orca call is made

### Requirement: The map is data and is checked at load
The default map SHALL be `backlog` to `todo`; `active`, `blocked` and `auto` to `in-progress`; `in-review` to `in-review`; `complete` and `archived` to `completed`. `orca.status_map` MAY override entries. A stage name that is not a stage, or a value that is not a status id, SHALL be an error naming the key when the config loads.

#### Scenario: Misspelled stage in the override
- **WHEN** `orca.status_map` contains `actve: in-progress`
- **THEN** loading the config fails and names `actve`

### Requirement: Projection never fails the stage change
A missing Orca, a directory that is not an Orca workspace, or a refused call SHALL print one line and leave the stage as written, with exit status 0.

#### Scenario: Orca not installed
- **WHEN** `set-stage` runs with `orca.status: project` and no Orca CLI
- **THEN** the stage is written and one line says the status was not projected

### Requirement: Backfill is explicit
`workspace status` SHALL list each workspace with its current and wanted status and write nothing; with `-apply` it SHALL set the wanted status. `-all` covers every workspace Orca lists for the repository.

#### Scenario: Dry run
- **WHEN** `specsync workspace status -all` runs
- **THEN** it prints the differences and changes no status
