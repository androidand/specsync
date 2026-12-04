# Pull ends intake without adding a stage

## Why

`pull` moves an intake issue from `stage:intake` to `stage:active`. Labels are opt-in with `-labels`, and without it
nothing ever removes `stage:active` again, so the issue keeps a stage that stops being true.

## What Changes

- `pull` removes `stage:intake` from the pulled issue and adds no `stage:*` label. A sync with `-labels` adds the
  stage as for any change.

## Out of scope

- Removing `stage:active` from issues that earlier pulls labelled.

## Release note

`pull` no longer adds `stage:active`; it only removes `stage:intake`.
