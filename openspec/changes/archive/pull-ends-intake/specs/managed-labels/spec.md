## ADDED Requirements

### Requirement: Pull ends intake without adding a stage
`pull` SHALL remove `stage:intake` from the pulled issue and SHALL NOT add a `stage:*` label.

#### Scenario: Pulling an idea
- **WHEN** `specsync pull -issue 12` runs on an issue labelled `stage:intake`
- **THEN** the issue loses `stage:intake` and gains no `stage:active`
