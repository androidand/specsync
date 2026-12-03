## ADDED Requirements

### Requirement: No label changes on existing issues without the opt-in
Without `-labels`, specsync SHALL NOT add or remove labels on an existing issue during a change sync or `archive`.

#### Scenario: Plain change sync
- **WHEN** an existing change issue carries `specsync`, `stage:active` and a hand-set `priority:1`, and `specsync -change x` runs without `-labels`
- **THEN** the issue keeps all three labels

#### Scenario: Archive without the opt-in
- **WHEN** `specsync archive -change x` runs without `-labels`
- **THEN** no label is added to the issue

#### Scenario: Opted in
- **WHEN** `specsync archive -change x -labels` runs
- **THEN** the issue gets `spec:archived`
