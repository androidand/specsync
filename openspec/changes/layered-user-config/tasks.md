# Tasks

## Slice 1: Layers
- contract: LoadWays returns one effective config from built-in, user, workspace and repo layers, with the source of each key. With no user config nothing changes.
- budget: files<=8, lines<=500

- [x] 1.1 Locate the user config (`$SPECSYNC_USER_CONFIG` for tests, XDG, home) in one function shared with `default-store`
- [x] 1.2 Parse the user config: allowed top-level keys, `workspaces` entries with `root`, repo-only keys refused, issues carry the file
- [x] 1.3 Match a workspace: expand `~/` and `$VAR`, resolve symlinks, deepest containing root wins
- [x] 1.4 Merge per key across layers; record the source of each key
- [x] 1.5 Expand `~/` and `$VAR` in `worktrees.dir` and `worktrees.path` from any layer
- [x] 1.6 Tests: no user config, user only, workspace over user, repo over both, deepest root, symlinked root, list replaces, repo-only key refused, bad root

## Slice 2: Trust and doctor
- after: 1
- contract: Hooks only need trust when the repo file defines them; doctor shows sources.
- budget: files<=6, lines<=250

- [x] 2.1 `start` and `cleanup` ask for trust only for hooks from the repo file
- [x] 2.2 `specsync doctor config` shows the user config path, the matched workspace and the source of each set key
- [x] 2.3 Tests: user hooks run untrusted; repo hooks still refused untrusted

## Slice 3: Docs
- after: 2
- contract: The user config is documented once and the feature list shows it.

- [x] 3.1 README and `docs/flow-verbs.md`: the user config, an example with two workspaces, precedence
- [x] 3.3 Docs: protections never weaken, hooks add up, the file-mode check

## Slice 4: Protections never weaken
- after: 2
- contract: Refusal lists add up, safety choices take the stricter value, hooks from every layer run with only the repo's needing trust, a user config others can write is a problem.
- budget: files<=6, lines<=300

- [x] 4.1 Merge rules in `mergeLayers`: union for refusal lists, concatenation for hooks, stricter value for `remote_branch`, `archive`, `min_age_days`, `force`
- [x] 4.2 `HooksNeedingTrust`: `start` and `cleanup` ask trust for the repo file's hooks only; untrusted means nothing runs
- [x] 4.3 Report a user config that group or others can write
- [x] 4.4 Tests: table per rule, a workspace cannot weaken the user, hook order and refusal, cleanup trust, file mode

## Slice 5: Release
- after: 4
- contract: The feature list shows it and every commit links to the tracker issue.

- [x] 5.1 `site/features.json`
- [x] 5.2 Tracker issue (#251), then `specsync changelog -fail-on-unlinked-commits`
