---
name: specsync
description: >
  SpecSync/OpenSpec planning and tracker workflow. Use whenever a repository
  uses SpecSync and the task involves planning work, implementing a planned
  change, creating or updating an OpenSpec change, issues, tasks,
  synchronization, reconciliation, related work, release impact, completion,
  or archiving. Use this skill before guessing SpecSync CLI behavior.
---

# SpecSync

OpenSpec files are the source of planning truth. GitHub Issues are the collaboration projection. Always dry-run before writing.

specsync handles **tracker sync** (OpenSpec ↔ GitHub/Beads).

## Basic Workflow

1. **Create or pull**: `specsync pull -issue N` or create a change in `openspec/changes/<slug>/`
2. **Implement**: Write code, update `tasks.md`
3. **Sync**: `specsync -dry-run -change <slug>` then `specsync -change <slug>`
4. **Complete**: All tasks checked → `specsync -change <slug>` → `openspec archive <slug>`. Bare `specsync` only prints the commands; syncing every change needs `-all`.

## Core Commands

**Sync changes to GitHub:**
```bash
specsync -dry-run -change <slug>   # preview
specsync -change <slug>             # push to GitHub
```

**Repo has no `openspec/`? That is normal, not a blocker.** Make a scratch one that git never sees, then pull:
```bash
specsync init                       # ./openspec/changes/ + local git exclude; idempotent
specsync pull -issue N -init        # same, then pull (nothing is created without init/-init)
```
Work, `specsync -change <slug>`, and never commit `openspec/`. A shared store works too: `-store <id>`, or `SPECSYNC_DEFAULT_STORE` / `default-store:` in `~/.config/specsync/config.yaml`.

**Pull issues into specs:**
```bash
specsync pull -issue N [-change <slug>]
specsync pull -issue N -worktree   # also creates/reuses the change's worktree, as start does
```
One issue, one branch, one worktree — don't stack unrelated changes on whatever branch is currently checked out. `specsync start <slug|issue>` makes the worktree from the `worktrees:` config (spec-first, or after a pull); `pull -worktree` does it on the issue-first path. Open the pull request with `specsync pr open` once `specsync pr prep` passes.

**Orca workspace hooks** (`orca.yaml` `scripts.setup` / `scripts.archive`):
```bash
specsync workspace setup            # change from branch or Orca's linked issue (pulled if new) → active
specsync workspace archive -sync    # stage back to auto, projected to the tracker
```

**Bind an already-existing change to an already-existing issue:**
```bash
specsync adopt -issue N [-change <slug>]
```
Use this — never hand-edit the `<!-- specsync:change=<slug> -->` marker into an
issue body yourself. Marker discovery goes through search indexing, which lags
writes by seconds to minutes; a sync inside that window finds nothing and
creates a duplicate issue. `adopt` writes the ref cache first, so the link
holds immediately regardless of indexing.

**See where your work stands** (use this instead of hand-running `git status`, `git rev-list` and `gh pr view`):
```bash
specsync status                # current worktree: PR, checks, review, unpushed/uncommitted, base moved
specsync status -json          # same facts for agents; read `attention` and `sync` (add -reviewers for reviewers)
specsync status -everything    # every change; -state=off for local git facts only
specsync status -table         # the work, its related issues and their PRs as one table: checks, requested reviewers, review state, size
specsync status -table -urls   # plus a plain URL list for pasting; on a terminal the numbers are clickable links anyway
specsync overview -table       # the same table for all work in all repositories
specsync overview -epic owner/repo#N  # every sub-issue and checklist child of an epic, also with no local change
```
`attention` lists what needs a person; `sync` is advice (commands as text) that status never runs. `resume` says how to pick the work up again (`cd <worktree>`, or an agent session when `-sessions-cmd` / `SPECSYNC_SESSIONS_CMD` names a provider) and `lastNote` is the last `specsync note`.

**Find related work:**
```bash
specsync scan <path...> [topic]
specsync changes --json             # list all
```

**Link related changes:**
```bash
specsync link <change1> <change2>
```

**Mint a coordination epic and wire its children:**
```bash
specsync epic "Feature X" --repo owner/planning --child owner/backend#12 --child frontend-slug
```
On GitHub the children become sub-issues of the epic. A child that already has
another parent, or that GitHub refuses to nest, is linked through `## Related`
instead (listed on the epic, with a backlink on the child), and the run says which.

**Get help on any command:**
```bash
specsync agent-help <command>      # read documentation
specsync agent-help <command> --json  # machine-readable
specsync agent-help                # overview
```

## All Commands

<!-- specsync:commands:start -->
**See what is going on** (start: `specsync changes`)
- `audit` — Audit OpenSpec changes for structural issues.
- `audit-tasks` — Audit that task status matches code changes (dogfooding).
- `changes` — List all OpenSpec changes with status.
- `flow` — Show this repo's flow and mark where your current work is in it.
- `ideas` — List open stage:intake issues for the repo.
- `next` — Say the next step for your current work, and the command for it.
- `overview` — List all work in all repositories, grouped by epic.
- `relate` — Show the work connected to a change or a file path.
- `resolve` — Find the issue, pull requests, change and worktrees any identifier belongs to.
- `scan` — Scan for existing work in a code area or topic.
- `status` — Show where your current work stands, or every change with -everything.
- `trace` — Trace dependencies and relationships of a change.

**Plan work** (start: `specsync pull -issue <n>`)
- `adopt` — Bind an existing local change to an existing tracker issue, when neither one knows about the other.
- `epic` — Create a coordination issue and wire children to it.
- `idea` — Capture a free-text idea as a stage:intake issue.
- `init` — Create a scratch openspec/ here and keep it out of git.
- `link` — Cross-link two or more OpenSpec changes.
- `new` — Create a change from a short template, after showing likely duplicates; the issue is created only on -yes.
- `note` — Append a discovery line to a change's discoveries.md.
- `park` — Stop work so another session can resume: save, set the stage and leave a note.
- `pull` — Pull an issue into a local OpenSpec change.
- `save` — Commit your work safely: refuses secrets and forbidden trailers, pushes only when asked.
- `set-priority` — Set or unset a change's numeric priority override.
- `set-stage` — Set the workflow stage of a change.
- `slice` — Start a slice: create its branch and worktree, stacked on the previous slice.
- `slices` — List a change's slices with progress, order, budget and state.
- `spinoff` — Spin off emergent work from a discovery.
- `start` — Start or resume work on a change in its own worktree, the same way every time.
- `update` — Bring your branch up to date with its base or upstream: a plan first, then -apply.
- `workspace` — Workspace hooks: setup finds the change from the branch or Orca's linked issue and sets it active; archive sets it back to auto.

**Sync with the tracker** (start: `specsync -dry-run -change <slug>`)
- `sync` — Synchronize an OpenSpec change with GitHub Issues.

**Review and release** (start: `specsync verify`)
- `archive` — Archive a completed change: final push, close, then retention.
- `changelog` — Generate release notes from OpenSpec changes and commits.
- `gates` — Run the repo's configured gates in order and stamp the commit when they pass.
- `lint` — Check titles and issue or PR text against the short-text standard.
- `pr` — Check a branch is ready for a pull request (prep) and open one with a short generated body (open).
- `pr-body` — Generate the correct PR body fragment for a change.
- `release-plan` — Inspect release impact and generate release notes.
- `review-map` — Turn a branch into a review checklist, or prove a rewritten branch has the same content.
- `validate` — Validate OpenSpec change structure.
- `verify` — Verify PR references to their change issues, or with -refs the commit and request references in change documents.

**Housekeeping** (start: `specsync doctor`)
- `agent-help` — Show how to use any specsync command, for people and agents.
- `cleanup` — List finished worktrees and, with -apply, remove them and their branches.
- `doctor` — Diagnose skill installation, environment, and context health.
- `install-skill` — Install the specsync skill for your coding agent.
- `version` — Print the specsync version.
<!-- specsync:commands:end -->

## Key Safety Rules

- **Always dry-run first**: `-dry-run` shows what will happen without writing
- **Always pass `-change`**: Without it, syncs every change (usually not what you want)
- **Confirm git remote**: The repo target is detected from `git remote` or `-repo owner/name`

## More Information

For detailed guidance on any command, use `specsync agent-help` — this CLI is self-documenting, so reach for it instead of guessing at flags.

For workflow patterns, see `AGENTS.md` in the repository (if the project has one).

## Install

```bash
specsync install-skill --all              # install for all supported agents
specsync install-skill --claude-code      # Claude Code only
specsync install-skill --agents           # Codex, OpenCode, and other Agent Skills hosts
```

`--codex` and `--opencode` are aliases for `--agents`.

This file is the entire installed skill — kept compact so it costs little context; its command list is generated from the binary. Detailed reference material lives in `specsync agent-help` (on-demand, per command) rather than in extra files bundled with the install.

For diagnostics: `specsync doctor`

<!-- specsync-skill-version: 0.0.30 -->
