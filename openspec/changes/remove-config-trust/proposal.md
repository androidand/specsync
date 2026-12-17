# Remove config trust

## Why

`specsync trust` recorded a hash of `openspec/specsync.yml` per checkout path, and gates, start
hooks and cleanup hooks refused to run until it matched. It never protected anyone:

- It hashed only `specsync.yml`. The commands it lists (`make verify`, `npm test`) live in the
  Makefile or `package.json`, which a changed branch can edit without any new prompt.
- `start` already installs dependencies, which runs the repository's own scripts with no check.
- Gates run on code the user is about to push, which they run anyway when they test it.
- `cleanup -apply` runs the main checkout's cleanup hooks over many worktrees without a person
  present. Those hooks come from the same repository file as its Makefile, which the user's own
  builds and tests already run, so trust added nothing there either.
- Keyed by path, it asked again for every new worktree of a repository already trusted, with a
  byte-identical file, so a one-worktree-per-change flow met it on every change.

Users who want to gate untrusted code already have tools built for it (editor workspace trust,
`direnv`, `mise`). specsync's version stopped the honest case and let the dishonest one through.

## What Changes

- **BREAKING** Remove `specsync trust` and the trust record. Gates, start hooks and cleanup hooks
  run as written.
- `next` and `flow` point at `specsync gates` instead of `specsync trust`.
- `doctor config` no longer reports a trust state; its JSON drops the `trusted` field.
- An existing `~/.config/specsync/trust.json` is ignored and can be deleted.

## Impact

`trust.go` and `cmd_trust.go` are deleted; gates, start, slice, pull, cleanup, flow and doctor lose
their trust checks. Scripts that call `specsync trust` must drop the call.
