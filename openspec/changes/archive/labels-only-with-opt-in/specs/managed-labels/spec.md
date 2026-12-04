## ADDED Requirements

### Requirement: No label changes on existing issues without the opt-in
Without `-labels`, specsync SHALL NOT add or remove `specsync`, `stage:*` or `spec:archived` labels on an existing issue during a change sync or `archive`.

#### Scenario: Plain change sync
- **WHEN** an existing change issue carries `specsync`, `stage:active` and a hand-set `priority:1`, the change sets no priority, and `specsync -change x` runs without `-labels`
- **THEN** the issue keeps all three labels

#### Scenario: Archive without the opt-in
- **WHEN** `specsync archive -change x` runs without `-labels`
- **THEN** no label is added to the issue

#### Scenario: Opted in
- **WHEN** `specsync archive -change x -labels` runs
- **THEN** the issue gets `spec:archived`

### Requirement: Priority follows the change
specsync SHALL sync `priority:<n>` from the change's priority with or without `-labels`, replacing any other `priority:*`, and SHALL leave `priority:*` alone when the change sets no priority.

#### Scenario: Change priority replaces a hand-set one
- **WHEN** the change sets priority 2 and the issue carries `priority:1`
- **THEN** the issue ends with `priority:2` and not `priority:1`

#### Scenario: No priority in the change
- **WHEN** the change sets no priority and the issue carries `priority:1`
- **THEN** the issue keeps `priority:1`
