# GitHub issue types instead of type labels

## Why

specsync classifies the issues it creates with labels: `type:epic` on an epic,
`type:slice` on a slice, `kind:bug|task|followup` on a spin-off, and reads
`type:epic` back to decide whether an issue is an epic (`topology.go`). GitHub now
has native **issue types**. Where a team has set them up, types are what boards,
filters and the sub-issue UI use, so a label is a second, weaker copy of the same
fact, and teams that adopted types expect tools to set them.

Issue types are configured per owner, not globally: one owner may offer
`Task, Bug, Epic`, another `Task, Bug, Feature`, and type names mean different
things to different teams (an `Epic` may carry GitHub's stock *Feature*
description). Labels are per repository too. specsync is used across many teams'
workflows, so it cannot assume a type exists or guess what a team's type means:
it looks for the exact type a kind maps to, uses it when present, and otherwise
leaves classification to the explicit label opt-in.

## What Changes

- **Detect** the repository's issue types once per run (GraphQL
  `repository.issueTypes { name isEnabled }`) and cache them alongside the label
  cache. Treat a query error or an empty list as "types unavailable".
- **Exact mapping, no substitutes.** Each specsync kind maps to one type name:
  epic → `Epic`, bug → `Bug`, task and follow-up → `Task`. specsync sets the type
  only when the repository offers a type with exactly that name (case-insensitive,
  enabled). It never falls back to another type: a repository without `Epic` does
  not get `Feature` for an epic unless its config maps epic → `Feature`
  explicitly.
- **Kind labels are opt-in too.** A kind label (`type:epic`, `kind:*`) is a
  managed label: it is added only with `-labels`, and then only when the mapped
  type is missing. For an epic:

  | Epic type offered | `-labels` | Result |
  |---|---|---|
  | yes | no | type Epic, no labels |
  | yes | yes | type Epic, label `specsync` |
  | no | no | no type, no labels |
  | no | yes | labels `specsync`, `type:epic` |

  Spin-offs follow the same table with `Bug` / `Task` and `kind:*`. Without a type
  or label an epic is still identified by its `specsync:change=epic:` body marker
  and its native sub-issues.
- **Read any signal.** "Is this an epic?" (and any other kind check) is true when
  the issue's type matches, it carries the legacy label, or its body has the
  specsync marker, so issues created before this change, or in repos without
  types, keep working.
- **Never fail on classification.** A type that cannot be set (disabled,
  insufficient permission) is skipped with a one-line notice, and the label is
  added only if `-labels` is on. Sync never aborts for classification alone.
- **Migrate on touch.** When specsync updates an issue whose repo now offers the
  mapped type, it sets the type and removes the now-redundant legacy label. No
  bulk migration command in this change.
- **Override, per repository.** specsync config may map any kind to another type
  name (epic → `Feature`, bug → `Defect`), rename the kind labels, or set `none`
  to never set types. The defaults follow GitHub's built-in type names, so a
  standard setup needs no config; a team with its own conventions configures
  them instead of patching specsync.

Slices have no native type; on GitHub they are already native sub-issues of
their change, so the relation identifies them, and `type:slice` follows the same
label opt-in. Finding slices by that label stays as a read fallback.

Depends on `labels-opt-in-on-every-push`, which routes every push path (epic and
slice creation included) through the managed-label gate.

### Out of scope
- A bulk `specsync migrate-types` over existing issues.
- Setting a type on the change's own main issue (it is neither epic nor bug;
  decide later whether `Feature`/`Task` fits).
- Building GitLab or Jira providers. This change defines the provider capability
  (list types, set/read type) and the neutral kind mapping so they slot in; see
  `design.md` for how each tracker maps.
