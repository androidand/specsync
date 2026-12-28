# Project a change's stage onto its Orca workspace status

## Why
Orca's workspace board has one status per workspace, set by hand, and every new
workspace starts as `in-progress`. specsync already knows where a change stands
(`backlog`, `active`, `blocked`, `in-review`, `complete`, `archived`) and already
talks to Orca through `workspace setup|archive`. The two never meet, so the board
shows every workspace as in progress however far along its change is, and nobody
can read it.

## What Changes
- When a change's stage changes in an Orca workspace, specsync sets that
  workspace's board status with `orca worktree set --workspace-status`, through
  the same Orca lookup `workspace` already uses.
  - Edge-triggered: it runs when the stage is set, not on every command, so a
    card a person drags stays where they put it until the stage next changes.
  - Opt-in: `orca.status: project` in `openspec/specsync.yml`. Off by default,
    because Orca's own tracker status sync can also move status and only one of
    them should.
  - Default map, overridable by `orca.status_map`:
    `backlog` to `todo`; `active`, `blocked`, `auto` to `in-progress`;
    `in-review` to `in-review`; `complete`, `archived` to `completed`.
  - Never fatal: no Orca, not an Orca workspace, or a refused call prints one
    line and leaves the stage change as it was.
- `specsync workspace status [-all] [-apply]`: show, and with `-apply` write, the
  status each workspace should have, for a backlog of cards set before the
  projection existed. Dry run by default.

## Impact
New config keys under `orca:`; `set-stage`, `workspace setup` and
`workspace archive` call the projection after they write the stage. Nothing
changes for a repo that does not set `orca.status`.

## Out of scope
- Reading the board back into the stage. Orca does not say who moved a card, so a
  move cannot be told from a stale value; the board follows the stage, never the
  other way round.
- GitHub Projects boards: `-project` and `-status-map` already own those.
- Orca's Linear sync: untouched. Enable it or this, not both.
