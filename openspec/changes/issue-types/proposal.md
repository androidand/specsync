# GitHub issue types instead of type labels

## Why

specsync classifies the issues it creates with labels: `type:epic` on an epic,
`type:slice` on a slice, `kind:bug|task|followup` on a spin-off, and reads
`type:epic` back to decide whether an issue is an epic (`topology.go`). GitHub now
has native **issue types**. Where a team has set them up, types are what boards,
filters and the sub-issue UI use, so a label is a second, weaker copy of the same
fact, and teams that adopted types expect tools to set them.

Issue types are configured per owner, not globally: one organization may offer
`Task, Bug, Epic`, another `Task, Bug, Feature`, a personal account or an older
setup none at all, and every team names and uses them its own way. Labels are per
repository too. specsync is used across many teams' workflows, so it cannot
assume either exists or what a team calls its types: it looks, applies a sensible
default mapping, lets each repository override it, and falls back to labels.

## What Changes

- **Detect** the repository's issue types once per run (GraphQL
  `repository.issueTypes { name isEnabled }`) and cache them alongside the label
  cache. Treat a query error or an empty list as "types unavailable".
- **Classify by type first.** Each specsync issue kind maps to a type name:
  epic → `Epic`, bug → `Bug`, task and follow-up → `Task`. When the repository
  offers that type (case-insensitive name match, enabled), set it on create and
  do **not** add the matching `type:*` / `kind:*` label. When it does not, fall
  back to today's label exactly as now.
- **Respect the label opt-in everywhere.** `desiredLabels()` returns a caller's
  `item.Labels` unchanged, which skips the managed-labels opt-in (`-labels`).
  Epic creation always passes `specsync, type:epic` and slice creation
  `specsync, type:slice`, so those labels come back on every sync even where a
  team has not opted in. Every push path goes through the same gate: the
  `specsync` label only when labels are opted in, and a kind label only as the
  type fallback described above.
- **Read either.** "Is this an epic?" (and any other kind check) is true when the
  issue's type matches, it carries the legacy label, or its body has specsync's
  `specsync:change=epic:` marker, so issues created before this change, or in
  repos without types, keep working.
- **Never fail on a missing type or label.** A type that cannot be set (not
  offered, disabled, insufficient permission) degrades to the label with a
  one-line notice; a label that cannot be created degrades to no classification
  with a notice. Sync never aborts for classification alone.
- **Migrate on touch.** When specsync updates an issue whose repo now offers the
  type, it sets the type and removes the now-redundant legacy label. No bulk
  migration command in this change.
- **Override, per repository.** specsync config may map any kind to a different
  type name (e.g. epic → `Feature` where the owner has no `Epic`, bug → `Defect`),
  change the fallback label names, or set `none` to keep label-only behaviour.
  The defaults (`Epic`, `Bug`, `Task`) follow GitHub's built-in type names, so a
  repository with a standard setup needs no config; a team with its own
  conventions configures them instead of patching specsync.
- **Keep labels opt-in where teams rely on them.** A config switch keeps adding
  the legacy label alongside the type, for teams whose automation or saved
  filters still read labels.

Labels that are not classification (`specsync`, `spec:archived`,
`stage:intake`) are unchanged. Slices have no native type, but on GitHub they are
already native sub-issues of their change, so the relation identifies them: a new
slice gets `type:slice` only when labels are opted in. Finding slices by that
label stays as a read fallback for slices created before this change.

### Out of scope
- A bulk `specsync migrate-types` over existing issues.
- Setting a type on the change's own main issue (it is neither epic nor bug;
  decide later whether `Feature`/`Task` fits).
- Building GitLab or Jira providers. This change defines the provider capability
  (list types, set/read type) and the neutral kind mapping so they slot in; see
  `design.md` for how each tracker maps.
