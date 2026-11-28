# Share settings across repos with a user config

## Why

Worktree layout, save rules and PR confirmations are set per repository in `openspec/specsync.yml`. Someone who keeps all their repos the same way has to copy the same `worktrees:` block into every repo, and a repo they do not own (or have not set up yet) gets the flat default. `specsync start` cannot be the one way to start work while half the repos lay worktrees out differently.

People also keep separate workspaces, for example personal projects under one folder and an employer's under another, with different conventions in each.

## What Changes

- The user config (`$XDG_CONFIG_HOME/specsync/config.yaml`, else `~/.config/specsync/config.yaml`, the file that already holds `default-store`) may set the `worktrees`, `save`, `pr`, `cleanup` and `sync` sections for every repo.
- A `workspaces:` list in the same file sets those sections for repos under a folder: each entry has a `root:` and the sections. The deepest root that contains the repo's main checkout applies.
- Precedence, per key: the repo's `openspec/specsync.yml`, then the matching workspace, then the user's top-level sections, then the built-in default. A list replaces, it does not merge.
- Paths in the user config may start with `~/` or use `$VAR`. A relative `worktrees.dir` is taken from the repo's main checkout, as in the repo file, so one setting works on any machine.
- Hooks from the user config run without `specsync trust`: the user wrote them. Hooks from a repo file still need trust.
- `specsync doctor config` names where each effective value came from and reports problems in the user config with its file and line.
- Keys that only make sense per repo (`gates`, `flow`, `board`, `text`, `ideas_repo`) are refused in the user config.
- The built-in default does not change.

## Out of scope

- A per-repo override file outside the repo.
- Merging lists across layers.
- Moving worktrees that already exist.

## Release note

Set `worktrees`, `save`, `pr`, `cleanup` and `sync` once for all your repos, or per workspace folder, in `~/.config/specsync/config.yaml`; a repo's own `openspec/specsync.yml` still wins.
