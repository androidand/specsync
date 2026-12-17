# Moving a personal script onto the flow verbs

If a script or skill set already starts work, runs checks and opens pull requests, keep only the
judgement in it and call these verbs for the mechanics. Local conventions move to
`openspec/specsync.yml`; nothing project-specific lives in specsync.

| Your script does | Call | Config |
|---|---|---|
| create a worktree and branch, run setup | `specsync start <slug>` | `worktrees.dir`, `worktrees.path`, `worktrees.branch`, `worktrees.hooks`, `worktrees.launcher` |
| write the issue | `specsync new <title>` | the text standard under `text:` |
| commit, refuse secrets and trailers, push | `specsync save -m ... [-push]` | `save.forbid_trailers`, `save.forbid_files` |
| lint, types, tests, then remember it passed | `specsync gates` | `gates:` |
| rebase or merge the base | `specsync update [-apply]` | `sync:` |
| check readiness, open the pull request | `specsync pr prep`, `specsync pr open [-push] [-sync]` | `pr.confirm`, `pr.forbid_title`, `pr.forbid_body` |
| stop for the day | `specsync park -m ...` | |

Things to know:

- `save` never stages untracked files unless named with `-add`, and never pushes without `-push`.
- `pr open` refuses unless `pr prep` passes and no pull request is open. Only a failed size check can be waived,
  with `-confirm oversized`. It pushes only with `-push` (the guards of `save -push`), and `-sync` marks the change
  `in-review` and syncs it after the request is created. `pr.forbid_title` and `pr.forbid_body` patterns are
  case-insensitive regular expressions matched against each line on its own.
- Every verb has a dry run, and `specsync next` still names the step you are on.

## Where worktrees go

`start`, `pull -worktree` and `slice start` make every worktree the same way. By default the folder is
`<dir>/<repo>-<slug>` (a slice adds `-slice-<n>`) and the branch follows `worktrees.branch`
(`{type}/{issue}-{slug}`). Set `worktrees.path` to choose another layout:

```yaml
worktrees:
  dir: ../worktrees
  path: "{dir}/{repo}/{name}"   # {name} is <issue>-<slug>, or <slug> without an issue
```

Placeholders: `{dir}`, `{repo}`, `{slug}`, `{issue}`, `{name}`. A template must contain `{slug}` or
`{name}`. With the Orca launcher, Orca gets the template's last folder as the workspace name, so a
layout that Orca also produces stays the same whichever tool creates the worktree.

## Settings for all your repos

A repo's `openspec/specsync.yml` describes that repo. Settings that describe how *you* work can live
once in your user config, `$XDG_CONFIG_HOME/specsync/config.yaml` (else
`~/.config/specsync/config.yaml`), and apply to every repo, including ones with no config of their
own. The sections it may set are `worktrees`, `save`, `pr`, `cleanup` and `sync`.

```yaml
# ~/.config/specsync/config.yaml
worktrees:
  dir: ../worktrees               # relative: beside each repo's main checkout, on any machine
  path: "{dir}/{repo}/{name}"
save:
  forbid_trailers: [Co-Authored-By]

workspaces:                       # per folder; the deepest root that holds the repo wins
  - root: ~/work                  # ~/ and $VAR are expanded, symlinks resolved
    worktrees:
      launcher: orca
    pr:
      confirm: [tests-run]
```

Each key is taken from the first layer that sets it: the repo's file, then the matching workspace,
then the top of the user config, then the built-in default. A flag or environment variable still
decides over all of them. `gates`, `flow`, `board`, `text` and `ideas_repo` stay per repo and are
refused here.

A repo cannot weaken a protection you set:

- Refusal lists add up across layers: `save.forbid_trailers`, `save.forbid_files`, `pr.confirm`,
  `cleanup.protect`.
- For a safety choice the stricter value wins, whichever layer sets it: `cleanup.remote_branch: keep`,
  `cleanup.archive: false`, the larger `cleanup.min_age_days`, `sync.force: never`.

Hooks from every layer run, yours first, each command once. Since yours run in every repo, specsync
reports a user config that other users can write (`chmod go-w` fixes it), and commands that run
hooks, push or delete refuse until it is fixed.

`specsync doctor config` names the user config, the workspace that matched and where each setting
came from; a combined setting names every layer, such as `user+repo`.

## Run the gates before every push

`specsync gates -if-stale` runs nothing when the gates already passed for this commit on a clean
tree, and runs them otherwise. Call it from a `pre-push` hook:

```sh
#!/bin/sh
# <git-dir>/hooks/pre-push, or the hooks folder your repo already uses; make it executable
exec specsync gates -if-stale
```

A failed gate stops the push. `git push --no-verify` is git's own way around a hook. `-if-stale`
cannot be combined with `-only`, because a partial run never leaves a stamp.
