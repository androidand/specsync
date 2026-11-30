# One worktree layout for every repo from the user config

## Why

`worktrees.path` sets where `start` and `pull -worktree` put a worktree, but only per repository. Someone who keeps every repository in one layout has to commit the same `worktrees:` block to each repository, including ones they share with a team that does not use specsync's worktree commands.

## What

- A `worktrees:` section in the user config (`~/.config/specsync/config.yaml`, or `$XDG_CONFIG_HOME/specsync/config.yaml`) is the default for every repository.
- Per key, the repository's `openspec/specsync.yml` wins; a key it leaves out comes from the user config.
- `pull -issue N -worktree` with `worktrees.path` names the worktree after the change it will pull (the issue's change marker, else its title), not after the bare issue number.
- Only `dir`, `branch`, `path` and `launcher` apply from the user config. `hooks` there is ignored for now: commands come only from a repository's own file, after `specsync trust`.

## Out of scope

This is the first step of #251 (layered user config), for the `worktrees` section only. Left to #251:

- the `save`, `pr`, `cleanup` and `sync` sections, `workspaces:` and the stricter-wins rules;
- hooks from the user config, and `doctor config` naming where each value came from.

## Release note

A `worktrees:` section in `~/.config/specsync/config.yaml` now sets the worktree layout for every repository that does not set its own.
