# The default store is not turned off by an openspec/ above the repository

## Why

The default store (`SPECSYNC_DEFAULT_STORE` or `default-store:` in the user config) applies when a repository keeps no
`openspec/`. The check walks from the working directory up to the filesystem root, so any `openspec/` above the
repository turns the default store off for every repository below it. A workspace folder that holds its own planning
(`~/dev/openspec` next to `~/dev/<repo>`) is enough: every repository in that workspace then resolves to a missing
`./openspec` and the configured store is silently ignored.

## What

- The default store is skipped only when the repository itself has an `openspec/`: in the working directory or a
  folder between it and the top of its git working tree. A folder above the repository does not count.
- Outside git nothing changes: an `openspec/` in the working directory or a parent keeps the default store out.
- A repository subfolder whose repository top holds `openspec/` keeps today's behaviour (no default store).

## Out of scope

Resolving `openspec/` from a repository subfolder to the one at the top; a hint that names an ignored `openspec/`
above the repository.

## Release note

The default store now applies in a repository without `openspec/` even when a folder above the repository has one.
