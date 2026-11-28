# Tasks

## Slice 1: Layers
- contract: LoadWays returns one effective config from built-in, user, workspace and repo layers, with the source of each key. With no user config nothing changes.
- budget: files<=8, lines<=500

- [ ] 1.1 Locate the user config (`$SPECSYNC_USER_CONFIG` for tests, XDG, home) in one function shared with `default-store`
- [ ] 1.2 Parse the user config: allowed top-level keys, `workspaces` entries with `root`, repo-only keys refused, issues carry the file
- [ ] 1.3 Match a workspace: expand `~/` and `$VAR`, resolve symlinks, deepest containing root wins
- [ ] 1.4 Merge per key across layers; record the source of each key
- [ ] 1.5 Expand `~/` and `$VAR` in `worktrees.dir` and `worktrees.path` from any layer
- [ ] 1.6 Tests: no user config, user only, workspace over user, repo over both, deepest root, symlinked root, list replaces, repo-only key refused, bad root

## Slice 2: Trust and doctor
- after: 1
- contract: Hooks only need trust when the repo file defines them; doctor shows sources.
- budget: files<=6, lines<=250

- [ ] 2.1 `start` and `cleanup` ask for trust only for hooks from the repo file
- [ ] 2.2 `specsync doctor config` shows the user config path, the matched workspace and the source of each set key
- [ ] 2.3 Tests: user hooks run untrusted; repo hooks still refused untrusted

## Slice 3: Docs
- after: 2
- contract: The user config is documented once and the feature list shows it.

- [ ] 3.1 README and `docs/flow-verbs.md`: the user config, an example with two workspaces, precedence
- [ ] 3.2 `site/features.json`; `specsync changelog -fail-on-unlinked-commits`
