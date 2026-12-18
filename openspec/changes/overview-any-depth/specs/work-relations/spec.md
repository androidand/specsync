## ADDED Requirements

### Requirement: Discover clones at any depth
specsync SHALL find main clones at every level below each root. It SHALL skip hidden folders and `node_modules`, and
SHALL NOT descend into a folder that has a `.git` entry: a main clone is listed, and a linked worktree is reached
only through its clone's `git worktree list`.

#### Scenario: Three levels down
- **WHEN** a root holds `a/b/c/repo`
- **THEN** `repo` is listed

#### Scenario: Worktrees in a folder under the root
- **WHEN** a clone's linked worktree sits in another folder under the same root
- **THEN** it is listed once, under its clone, and not as a clone of its own

### Requirement: Overview JSON carries the relations
`overview -json` SHALL include `edges`: every asserted relation (`from`, `to`, `kind`, `source`) with at least one
end among the listed rows, and an empty list when there are none.

#### Scenario: Blocked work
- **WHEN** a listed change is blocked by another issue
- **THEN** `edges` has `{from: <change>, to: <blocker>, kind: "blocked-by"}`
