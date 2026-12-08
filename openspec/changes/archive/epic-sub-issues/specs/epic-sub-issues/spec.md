## ADDED Requirements

### Requirement: Epic children are attached as native sub-issues
When the provider supports sub-issues, `specsync epic` SHALL attach each child as a sub-issue of the epic, SHALL skip a child that is already attached, and SHALL NOT re-parent a child that has a different parent.

#### Scenario: New child
- **WHEN** `specsync epic` runs for an epic whose child is not yet attached
- **THEN** the child becomes a sub-issue of the epic

#### Scenario: Already attached
- **WHEN** the child is already a sub-issue of the epic
- **THEN** specsync makes no attach call for it

#### Scenario: Child has another parent
- **WHEN** the child is already a sub-issue of a different issue
- **THEN** specsync leaves it there and reports it

### Requirement: No Related list duplicates the sub-issues
When sub-issues are used, the epic's `## Related` section SHALL list only the children that are not attached, and specsync SHALL NOT write a `## Related` backlink to the epic on its attached children. An attached child's existing `## Related` section is left as it is.

#### Scenario: Epic re-synced with sub-issues
- **WHEN** an epic whose children are all attached as sub-issues is synced
- **THEN** its regenerated body has no `## Related` section, and no child's body is edited

#### Scenario: A child fell back
- **WHEN** one child could not be attached
- **THEN** the epic's `## Related` section lists that child only, so the link survives the child's own next sync

### Requirement: Related list as fallback
specsync SHALL keep the `## Related` list for a provider without sub-issues, for a child the tracker refuses to nest and for a child with another parent, SHALL add the epic to a child's existing `## Related` list rather than replace it, and SHALL report which children fell back. A nesting error that is not a refusal SHALL be reported for that child and SHALL NOT produce a backlink.

#### Scenario: Transient nesting error
- **WHEN** nesting a child fails for a network, rate-limit or access reason
- **THEN** the run reports the child as not wired and neither the epic nor the child lists the other

#### Scenario: Provider without sub-issues
- **WHEN** the provider does not support sub-issues
- **THEN** the epic lists its children under `## Related` as before

#### Scenario: Child keeps its other related links
- **WHEN** a fallback child already has other `## Related` entries
- **THEN** the epic is added and the other entries stay

### Requirement: Children find their epic through the native parent
`topology` SHALL look up a child's epic from its native parent first and only then from a `## Related` link.

#### Scenario: Attached child without Related
- **WHEN** a child is a sub-issue of an epic and has no `## Related` section
- **THEN** topology reports that epic as the child's epic
