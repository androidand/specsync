# Changelog

All notable changes to this project are documented here. One entry per shipped
OpenSpec change — see the linked issues for the full spec and discussion.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- `orca.status: project` sets an Orca workspace's board status from its change's stage when `set-stage`, `workspace setup` or `workspace archive` writes it, with `orca.status_map` to override the map. `specsync workspace status [-all] [-apply]` backfills workspaces that already exist. (#305)

## [0.17.0] - 2026-12-18

### Added

- `specsync epic` attaches its children as native sub-issues instead of listing them in a `## Related` section. (#262)
- The `workspace` hook, `park` and `pr-body` no longer fail in repositories without OpenSpec, verbs run in a worktree find a scratch change in the main checkout, and every conventional branch type matches its change. (#259)
- GitHub issue types instead of type labels (#261)
- `pull -worktree` and `slice start` now use the configured worktree layout, branch type and hooks, like `start`. Breaking: without `worktrees.path`, `pull -worktree` makes `<dir>/<repo>-<slug>` on `{type}/{issue}-{slug}` instead of `<dir>/<owner>/<name>-<issue>` on `feat/<issue>` (a worktree an older version made is still found and reused); `slice start` makes `<dir>/<repo>-<slug>-slice-<n>`, and `worktrees.branch` now applies to slice branches; `pull -worktree` refuses until `specsync trust -yes` when start hooks are configured, and needs `-issue`; a relative `slice start -worktree-dir` is resolved from the main checkout, not the current directory. (#257)
- An epic's overview lists its GitHub sub-issues (#253)
- `pr prep` refuses the default branch and an invalid change and reports an already-open request; `pr open` can refuse title and body patterns, push first with `-push`, and mark the change in review with `-sync`. `pr prep -json` gains a `branch` check (listed first), `valid` and `request` checks, and the status `info`; `passed` stays the field to read. (#256)
- `specsync status -table` and `specsync overview -table` print the work, its issues and pull requests as one table with checks, requested reviewers and review state. (#243)
- A `worktrees:` section in `~/.config/specsync/config.yaml` now sets the worktree layout for every repository that does not set its own. (#254)

### Changed

- `## Blocked by` and `## Blocks` in `links.md` create GitHub issue dependencies again, and `sync` reports each edge it sets or fails to set, exiting non-zero on a failure. (#286)
- Without `-labels`, a change sync and `archive` no longer add or remove labels on existing issues. (#264)
- Epic and slice issues get specsync's labels only with `-labels`, at creation; existing issues' labels are left alone. (#263)
- Set `worktrees`, `save`, `pr`, `cleanup` and `sync` once for all your repos, or per workspace folder, in `~/.config/specsync/config.yaml`; a repo's own `openspec/specsync.yml` still wins, but cannot weaken a protection you set. (#251)
- `specsync resolve` finds the issue, pull requests, change and worktrees for any identifier — a number, URL, branch, review branch, worktree path, change slug or title words. (#296)

### Fixed

- A sync no longer fails on an archived change whose duplicate issues are all closed; it skips it with a note. (#283)
- `specsync cleanup` recognises work merged after GitHub's "Update branch", keeps listing requests when GitHub times out on a busy repository, and ignores a top-level `*.tsbuildinfo` file. (#271)
- The default store now applies in a repository without `openspec/` even when a folder above the repository has one. (#276)
- Sync finds a change's issue on GitHub by its exact marker, so a slug made of common words no longer fails the run. (#290)
- `specsync pull` now creates `openspec/changes/` when only that folder is missing, instead of failing. (#249)
- `pull` no longer adds `stage:active`; it only removes `stage:intake`. (#268)
- `link` and `epic` no longer erase the identity marker of an issue they add a related link to. (#280)
- Upgrading specsync now updates the skill files it installed, while still keeping ones you edited. (#284)
- `start` and `pull` refuse closed issues unless forced, pick `fix` for bugs, and fold accented letters to their base letter in slugs (`Översikt` → `oversikt`). (#258)

<!-- 3 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.16.0] - 2026-11-26

### Added

- Run `specsync gates -if-stale` in a pre-push hook to check a commit only when it has no passing stamp. (#238)
- Unified agent skill installation to follow the Agent Skills standard. `specsync install-skill --all` now installs to `~/.claude/skills/specsync/` (Claude Code) and `~/.agents/skills/specsync/` (Codex, OpenCode, and other Agent Skills hosts). `--codex` and `--opencode` are now aliases for `--agents`. CLAUDE.md imports AGENTS.md so Claude Code receives the same canonical repository policy as other agents. Run `specsync doctor` to check your installation. (#131)
- Choose where `start` and `pull -worktree` put worktrees with `worktrees.path`, for example `{dir}/{repo}/{name}`. (#237)

### Changed

- `specsync epic "Title" --child …` now works as documented, and a child slug always wires the change's own issue rather than a stray cached ref. (#247)
- `specsync` with no command prints its commands instead of syncing; syncing every change now needs `-all`. (#235)
- `make build` and `make install` now report the real version, such as `0.15.0-3-gabc1234`, instead of `dev`. (#232)

### Fixed

- release/claim must not create a phantom change directory (#207)
- A sync that fails must fail loudly (#130)
- CI now fails a pull request that contains a commit not linked to its change's issue. (#119)
- Say when a sync is about to open a new issue, and what it might duplicate (#164)

<!-- 4 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.15.0] - 2026-11-11

### Changed

- `specsync archive -reason not-planned|duplicate` closes an abandoned or duplicate change with the matching reason, without `-force`. (#209)
- `specsync changes -issues` shows each change's issue and state and flags changes whose issue was closed or whose tasks are all checked while the issue is open. (#208)
- Commands that act on one change (`set-stage`, `note`, `archive`) now find it from the branch you are on, including Orca's `<user>/<workspace>` branches. (#200)
- `specsync workspace setup` and `workspace archive` keep a change in step with an Orca workspace, turning a workspace started from an issue into a change. (#202)
- Plan a large change as slices in `tasks.md`, each with a contract, an order and a size budget, and see each slice's branch, worktree and pull request with `specsync slices`. (#194)
- `specsync status` and `specsync verify -size` now flag a branch that is too large or that mixes unrelated concerns, before review starts. (#193)
- `specsync review-map` turns a branch into a review checklist: what to read first, what is mechanical, and which commit introduced what, plus a check that a rewritten branch holds the same content. (#195)
- Smooth first use of specsync in a repo that has no openspec/ (#205)
- `specsync start` can create the change's worktree as an Orca workspace, linked to its issue (`worktrees.launcher: orca`). (#228)
- Add `specsync status`: the state of your current work, with PR, checks, review and local state. (#186)
- `specsync status` can now show how to resume each piece of work: the worktree to open, the last note on the change, and, through an optional external provider, the agent session that was working there. (#188)
- `specsync verify -refs` finds commit hashes and request references in your change documents that no longer resolve, for example after a rebase. (#196)
- Add `specsync next` and a `flow` section in `openspec/specsync.yml`: define your gates and steps once, and see the next step for the work in front of you. (#189)
- Add `specsync overview` for all work across repos, and show every related item in `specsync status`. (#187)
- Add `specsync cleanup`: list and remove finished worktrees and branches safely, and report the archive follow-up for their changes. (#190)

### Fixed

- Keep appended links out of dependency sections (#198)

<!-- 3 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.14.1] - 2026-10-22

### Changed

- Show where each change's issue, branch, and worktree live (#168)
- Cap the length of generated slugs (#166)
- `specsync agent-help` now guides agents toward one branch and worktree per issue, and documents `pull`'s existing `-worktree`/`-worktree-dir` flags. (#162)
- Support OpenSpec stores as a first-class spec root (#173)
- Reject unconsumed CLI arguments instead of silently dropping them (#170)
- Restore the topology command and fix stale "soon" badges on the site (#179)
- Trim low-value feature cards from the landing page (#181)
- Fixed: `sync -project` (and `openspec/specsync.yml`'s board target) now actually projects issues onto the configured GitHub Projects board — it previously reported `BoardConfigured: true` and silently did nothing. `pull` was unaffected; this restores parity for `sync`. (#159)

### Fixed

- name every available remedy in the unlinked-commit gate message (#171) (0a976c35)
- restore the topology feature card dropped by the store-support merge (#177) (2d313def)
- site soon-badge clearing didn't consider the local CHANGELOG.md fallback (fcfa7f57)

<!-- 4 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.14.0] - 2026-09-10

### Changed

- Adopt an existing issue into an existing change (#160)
- Fixed a duplicated "Tasks" heading in synced issue bodies. (#155)
- `specsync` and `stage:<stage>` labels are no longer added by default — issue identity was never based on them (the body marker is), and stage duplicates the Projects board Status column wherever a board is used. Pass `-labels` to `sync` to restore the previous always-on behavior. A sync without the flag also removes these labels from issues that already carry them from before this change. (#157)
- Synced issues now show title and task checklist by default; the proposal, original ask, design notes, and discoveries are one click away in collapsed sections instead of pushing the tasks down the page. No content is removed or moved out of the issue. (#152)

<!-- 6 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.13.2] - 2026-08-28

### Changed

- Fixed `TestImportPath` failing in any git worktree not literally named "specsync" (e.g. this repo's own `specsync-<change>` worktree convention) — it now checks the actual module-root invariant instead of a folder-name string match. (#150)

<!-- 1 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.13.1] - 2026-08-28

### Changed

- Fixed: `specsync -change <slug>` (and slug-based links.md entries) failed to resolve a change after `openspec archive` renamed its folder with a date prefix. Archived changes now resolve by their original slug — locally, across links.md, and via live GitHub lookup with no ref cache — so a sync run after archiving correctly projects the terminal `archived` stage instead of erroring or, worse, silently missing the issue and creating a duplicate. (#128)

<!-- 4 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.13.0] - 2026-08-27

### Changed

- `design.md` now syncs into the issue body as `## Design notes`, with automatic overflow to a linked issue comment when the combined body would exceed GitHub's size limit — no more silently-unsynced design decisions. (#139)

<!-- 1 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.12.1] - 2026-08-19

### Changed

- Fixed `specsync relate` silently running a live sync instead of erroring (it was already unwired; now it fails loudly like any other unknown subcommand). Fixed `agent-help`/`doctor` ignoring `--json` when placed after the subcommand name. Added `agent-help` entries for `doctor`, `epic`, `idea`, `ideas`, `archive`, `set-priority`, and `note`. Standardized CLI help text and docs on single-dash flag style throughout. (#135)

<!-- 3 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.12.0] - 2026-08-19

### Added

- `specsync doctor` now checks that the `openspec` binary is installed and reachable, reporting its path/version or a fix recommendation when missing; `doctor install --json` now also emits structured JSON. (#132)
- Idea intake command (#101)
- `specsync epic <title> --repo owner/name --child ...` mints a `type:epic` coordination issue and wires cross-repo children to it — local change slugs or existing issue references — idempotently. (#100)

<!-- 8 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.11.2] - 2026-08-13

### Added

- Idea intake command (#101)

<!-- 2 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.11.1] - 2026-08-10

### Fixed

- archive closeAndLabel pushed a blank-title WorkItem and never attached the label (1462356e)
- retry Find before create to close a duplicate-issue race (7cd024dd)

<!-- 1 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.11.0] - 2026-08-10

### Added

- add OpenSpec coordination support (references, worksets) (03a0dc5d)
- add archive lifecycle, board two-way merge, and MCP provider type (24dcc5a7)
- add LabelApplier interface and idea/ideas commands (520087f3)

### Fixed

- resync derived SKILL.md copies with the canonical minimal version (7a4ae8e5)
- set GH_TOKEN so gh-calling CI steps can authenticate (b40fad91)

<!-- 3 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.10.1] - 2026-08-10

### Added

- auto-update skills on binary upgrade (#120) (#121) (08801273)

<!-- 2 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.10.0] - 2026-08-10

### Added

- Added `specsync doctor` command for diagnosing and optimizing Claude Code token usage. Run `specsync doctor` to see installation status, detect duplicate skills, and get personalized recommendations. Use `specsync doctor --json` for automation and scripting. (#114)
- Advisory title suggestions: warn on unwieldy titles, never rewrite them (#52)
- Beads auto-detection requires a Beads database (#103)
- Board state reconciliation: three-way merge for shared workflow (#42)
- Add `specsync validate` CI gate (#64)
- directed dependency links (BlockedBy/Blocks) with GitHub dependency projection (2847f7be)
- add idea-intake-command spec; ignore .status files (2d46a1b0)
- PR-issue traceability with pr-body and verify subcommands (#??) (2e676aa7)
- correct archived import path record and add guard test (47b9dcf4)
- add audit-archived-not-merged change (5ba49132)
- add set-stage/set-priority tests and atomic write verification (#58) (6664afd9)
- add sorting, TASKS/TITLE columns, stage grouping to specsync changes (71225035)
- pluggable SpecSource interface with FileSpecSource and BeadsSource (844f7fee)
- reduce SKILL.md token cost to 60% (#12) (a4213098)
- add specsync audit command and shipped stage (#58) (d815df3d)
- pluggable SpecSource interface with FileSpecSource and BeadsSource (ecaf195e)
- surface external-close deferral in run output (f311c359)

### Changed

- Consolidated agent documentation to reduce duplication. AGENTS.md is now the authoritative agent guide; CLAUDE.md and .claude/CLAUDE.md are lightweight entry points that reference it. No content lost; improved organization and maintainability. (#117)
- Epic & sub-issue projection (#2)
- Linker resolves issue refs with source visibility (branch, cache) and slug-aware branch matching to prevent cross-change resolution. (#96)

### Fixed

- correct archived record, document import path, add guard test (correct-library-import-path) (000ece41)
- record the task merge base, don't drop it (0251e239)
- sync .claude SKILL.md with canonical (037202f5)
- require a .beads/ database to auto-select the Beads provider (09f1d6e4)
- require a project Beads database for auto-detection (#102) (0c9a635e)
- restore AuditTasks to audit.go; fix parseLinksMD 3-return-value call (4c4dd691)
- audit command syntax error, branch matching, archived immutability (5330792a)
- make links.md append-only, never rewritten (575f7dfe)
- build errors in traceability.go and make loadRefs/TasksComplete public (5a134148)
- remove merge conflict markers from changes_test.go (8ad300dc)
- only reverse a close specsync made itself (c5969271)
- two defects found reviewing the preceding three commits (c9e92751)
- remove relate case from main.go (belongs to work-graph change) (d07979d0)
- require a .beads/ database to auto-select the Beads provider (e5a0c9ca)
- repair CI workflow YAML indentation bug (f267b725)

<!-- 16 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.9.1] - 2026-07-27

### Added

- **Repo resolution is now explicit.** specsync resolves the target repository deterministically and always passes `--repo` to every `gh` invocation. Resolution order: `-repo` flag → `gh repo set-default` → `origin`. Fork-parent writes are refused by default; use `-repo` to override. Board resolution also gained a repository-local declaration: `openspec/specsync.yml` with `board: owner/number`. The `-project` flag and this config file are the only ways to set a board; the `SPECSYNC_PROJECT` env var is no longer used. (#76)
- Multi-provider sync (fan-out) (#24)
- Auto-detect Beads provider (#62)
- Link existing issues by reference, without scaffolding specs (#18)
- fix task dogfooding — audit-tasks command and reconcile all changes (#61) (03f09859)
- convergence check for 3-way board merge (#42) (#74) (04ea25a6)
- linker cleanup — LinkerResult, slug-matching, dead code removal (#97) (079b9132)
- spinoff subcommand — spawn linked child changes from discoveries (#9) (0c2bd80f)
- add --worktree flag to pull — create or reuse worktree (#51) (#72) (18c09518)
- add specsync validate command for change structure (#64) (#67) (22cfa581)
- spec-issue-linker — pull integration, Linker context resolution, skill doc (#95) (47cedb84)
- spec-issue-linker — Linker interface, resolvers, sync integration (8b752045)
- stable task ID — position-based mapping for rewritten task detection (#65) (#73) (b542d927)
- slug validation, archived priority, slug tests (#43) (b6f71361)
- slug validation, archived priority support (#43) (#75) (f0d8d40e)

### Changed

- Claim work in flight so concurrent agents don't collide (#78)
- Work graph (#19)

### Fixed

- Add `specsync audit` — a read-only command that cross-references archived OpenSpec changes against GitHub PRs to find archived changes whose PR was never merged. Also add a new `shipped` stage that represents the final step in the lifecycle: the PR has landed. (#59)
- apply changelog 0.9.1, bump npm to 0.9.1, archive linker-cleanup (#98) (ee000c8a)

<!-- 19 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.9.0] - 2026-07-17

### Added

- Advisory title suggestions: warn on unwieldy titles, never rewrite them (#52)
- The changelog now ignores commits that were reverted within the same release range, so net no-op work no longer produces entries describing behavior the release doesn't contain. (#53)
- Fail CI when a commit ships without a linked issue (#51)

### Fixed

- don't make push an alias — point it at sync instead (46f5478c)
- reject unrecognized leading arguments instead of silently falling through to sync (5893ebef)

<!-- 21 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.8.0] - 2026-07-16

### Added

- add three-phase workflow state management for SpecSync (0ba30bd4)
- phase 1 - implement SpecSource interface and OpenSpec implementation (1065b593)
- add SpecSourceFactory and --spec CLI flag (1094ca19)
- implement rich-change-state foundation (1ae74b8a)
- add change-status commands (partial) (36c7ddeb)
- implement three-way merge reconciliation with human-move detection (4b7bc5a2)
- add three-way merge infrastructure for board-state-reconciliation (8386fe9c)
- add explicit archive-completed execution (83898732)
- rework changelog, hero, IA, and a11y per review feedback (d0de2e57)
- complete change-status-cli with atomic writes and JSON output (fe6e6a39)

### Changed

- **Breaking:** repair set-stage/set-priority semantics; drop dead code and artifact docs (3cd81b7f)

### Fixed

- show unlinked-but-shipped commits too, not just spec-backed ones (07602bd3)

<!-- 15 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.7.0] - 2026-07-14

### Added

- resolve refs live at release time, wire into release CI (d0578292)
- render changelog from CHANGELOG.md, not the GitHub API (e2c18f8d)

### Fixed

- never let a failed build degrade committed content (9035465c)
- stop reading bare #N in commit prose as issue evidence (aeee62a9)

<!-- 1 internal commit(s) omitted (chore/docs/ci/...) -->

## [0.6.0] - 2026-07-14

### Added

- GitHub Projects (board) projection: opt-in `-project owner/number` (or
  `$SPECSYNC_PROJECT`) syncs an issue onto a GitHub Projects v2 board, maps
  the change's stage to the board's Status field, and assigns the acting
  viewer — unconfigured stays a complete no-op, zero board calls. (#37)
- `specsync changelog`: a Keep a Changelog section built from shipped OpenSpec
  changes via the trace graph — one entry per change, release notes authored
  at planning time, never a raw commit dump.

### Fixed

- Two-way sync no longer duplicates a GitHub issue after `pull` — the
  ref-cache key is now repo-stable, and a legacy pre-fix cache entry can no
  longer be mistaken for a different repo's issue and edited by accident. (#35)
- Board Status option names now resolve case-insensitively (a stock "To do /
  In Progress / Done" board no longer falls back to "Todo" for active work),
  and the promised stage→Status mapping is reachable via `-status-map` (or
  `$SPECSYNC_STATUS_MAP`).
