## ADDED Requirements

### Requirement: Discover clones at any depth
specsync SHALL find main clones at every level below each root given by `-root` or `SPECSYNC_ROOTS`, and two levels
below the default root. It SHALL skip hidden folders, `node_modules`, `vendor` and `Library` unless that folder is itself a clone, and
SHALL NOT descend into a folder that has a `.git` entry: a main clone is listed, and a linked worktree is reached
only through its clone's `git worktree list`.

#### Scenario: Three levels down
- **WHEN** a root holds `a/b/c/repo`
- **THEN** `repo` is listed

#### Scenario: No root named
- **WHEN** no root is given and the current clone's parent holds `a/b/c/repo`
- **THEN** `repo` is not listed

#### Scenario: Worktrees in a folder under the root
- **WHEN** a clone's linked worktree sits in another folder under the same root
- **THEN** it is listed once, under its clone, and not as a clone of its own

### Requirement: Overview JSON carries the relations
`overview -json` SHALL include `edges`: every asserted relation (`from`, `to`, `kind`, `source`) with at least one
end among the listed rows (a change, its PR or its branch); the other end is a listed row, a tracker reference, or
for `worktree` a path, and an empty list when there are none.

#### Scenario: Blocked work
- **WHEN** a listed change is blocked by another issue
- **THEN** `edges` has `{from: <change>, to: <blocker>, kind: "blocked-by"}`
