# Without the label opt-in, specsync leaves issue labels alone

## Why

Labels are opt-in with `-labels`, but two paths still change labels on existing issues without it. A plain change
sync removes `specsync`, `stage:*` and `priority:*` from the issue, including a priority someone set by hand, and
`archive` adds `spec:archived`. A team that never opted in still sees specsync edit its labels. Nothing in specsync
reads `spec:archived` back, so making it opt-in loses nothing.

## What Changes

- A change sync without `-labels` adds and removes no `specsync` or `stage:*` labels. With `-labels` it does as today.
- Priority is spec data and is synced with or without `-labels`: when the change sets a priority, the issue gets
  `priority:<n>` in place of any other `priority:*`; when the change sets none, specsync leaves `priority:*` alone, so
  a priority set by hand survives.
- `archive` adds `spec:archived` only with `-labels` (new flag on `archive`).
- The intake flow is unchanged: `idea` creates its issue with `stage:intake`, and `pull` moves an issue that carries
  `stage:intake` to `stage:active`.

## Out of scope

- Removing labels that earlier runs added.

## Release note

Without `-labels`, a change sync and `archive` no longer add or remove labels on existing issues.
