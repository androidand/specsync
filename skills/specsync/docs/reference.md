# Command Reference

## sync

Synchronize an OpenSpec change with GitHub Issues.

```
specsync [-dry-run] [-change <slug>] [-reconcile] [-close-completed] [-repo owner/name]
```

**Flags:**
- `-change <slug>` — Sync only this change (default: all changes)
- `-dry-run` — Preview without GitHub calls
- `-reconcile` (default true) — Merge task state back from GitHub
- `-close-completed` (default false) — Auto-close when all tasks checked
- `-repo owner/name` — Override auto-detected repo
- `-project owner/number` — GitHub Projects board
- `-provider` — github (default) or beads

## pull

Pull an issue into a local OpenSpec change.

```
specsync pull -issue <N> [-change <slug>] [-dry-run] [-repo owner/name] [-force] [-worktree [-type <type>] [-base <ref>] [-worktree-dir <dir>]]
```

**Flags:**
- `-issue <N>` (required) — Issue number to pull
- `-change <slug>` — Override auto-derived change name
- `-dry-run` — Preview without writing files
- `-repo owner/name` — Override auto-detected repo
- `-worktree` — Create (or reuse) the change's worktree the way `specsync start` does — the folder and branch from `worktrees:` in `openspec/specsync.yml` (default `<dir>/<repo>-<slug>` on `{type}/{issue}-{slug}`), a branch without upstream from the remote default branch after a fetch, `worktrees.launcher`, and the start hooks after `specsync trust -yes` — then run the pull inside it
- `-type <type>` — With `-worktree`, the branch type (default: `fix` for an issue of type Bug, labelled bug or titled "fix …", else `feat`)
- `-base <ref>` — With `-worktree`, the start point of a new branch (default: the remote default branch after a fetch)
- `-worktree-dir <dir>` — With `-worktree`, the folder for worktrees (default: `$SPECSYNC_WORKTREE_DIR`, else `worktrees.dir`, else `../worktrees`)
- `-force` — Pull a closed issue instead of refusing it

## adopt

Bind an existing local change to an existing tracker issue, when neither one knows about the other.

```
specsync adopt -issue <N> [-change <slug>] [-repo owner/name] [-dry-run] [-force]
```

**Flags:**
- `-issue <N>` (required) — Issue number to bind the change to
- `-change <slug>` — Change slug (default: derived from the current branch name, e.g. `feat/42-change`)
- `-dry-run` — Preview without writing anything
- `-force` — Rebind despite an existing, conflicting binding on either side
- `-repo owner/name` — Override auto-detected repo

Writes `.specsync/refs.json` *before* touching the issue body, so the link holds immediately and does not depend on search-index lag; then adds the identity marker to the issue body for durability. This is the missing third verb: `pull` is issue-first, `sync` is change-first, `adopt` declares that an already-existing pair are the same work. Never hand-edit the marker into an issue body yourself — see [safety.md](safety.md#adopting-an-existing-issue).

## link

Cross-link two or more OpenSpec changes.

```
specsync link [-dry-run] <change1> <change2> [<change3>...]
```

Creates `links.md` in each change with references to others. Arguments can be change slugs or issue references (`#N`, `owner/repo#N`, URLs).

## epic

Mint (or converge onto) a coordination epic issue and wire cross-repo children to it — the "feature X needs Y in the backend repo and Z in the frontend repo" workflow.

```
specsync epic <title> [--repo owner/name] [--child <slug|owner/repo#N|url>]... [--dry-run]
```

**Flags:**
- `--repo owner/name` — Repo the epic issue itself lives in (default: auto-detect from git remote). Only bare `#N` children resolve against it; `owner/repo#N` and URL children ignore it.
- `--child <slug|owner/repo#N|url>` — A child to attach; repeatable, may span different repos. A local change slug with no synced issue yet is synced automatically before being attached.
- `--dry-run` — Preview without creating or editing any issue.

Creates one epic issue (with the `Epic` issue type where the repo offers it; labeled `specsync`, and `type:epic` when there is no Epic type, at creation and only with `-labels`; an existing epic's labels and type are left as they are), keyed by an identity marker derived from the normalized title — re-running with the same title converges onto the same issue instead of duplicating it. Each child is wired to the epic (and the epic to each child) via a managed `## Related` section, upserted idempotently, until native GitHub sub-issue attachment (`epic-and-subissue-projection`) lands. Combine with `--blocked-by`/`--blocks` (once `issue-dependency-sync` lands) to record real dependency direction between children.

The epic's body is fully regenerated on every run — it is not a spec, so there is no `proposal.md` to preserve, and a manual edit to the issue body is overwritten on the next `specsync epic` call.

## scan

Scan for existing work in a code area or topic.

```
specsync scan [-json] [-openspecs dir1,dir2,...] [-references] <path...> [topic words]
```

Positional arguments split automatically:
- **Paths**: contain `/`, `*`, `?`, `[`; start with `.`; or exist as files/directories
- **Topics**: joined into search keywords

**Flags:**
- `-openspecs dir1,dir2,...` — Scan multiple local `openspec/` directories at once (e.g. sibling repos checked out side by side), instead of just this repo's own. Each entry is a path on disk; specsync does not fetch or clone anything remote.
- `-references` — Also show OpenSpec's own reference/workset relationships (sibling repos this project's `openspec/config.yaml` declares a dependency on via `references:`), as reported by `openspec context --json` / `openspec workset list --json`. Requires the `openspec` CLI and each sibling to be a real local checkout — specsync has no concept of a single shared spec repo that other projects consume instead of keeping their own `openspec/`.

## changes

List all OpenSpec changes with status.

```
specsync changes [--stage <stage>] [--json]
```

**Stages**: backlog, active, blocked, in-review, complete, archived

## set-stage

Set the workflow stage of a change.

```
specsync set-stage <slug> <stage>
```

**Stages**: backlog, active, blocked, in-review, complete, archived, auto

## release-plan

Inspect release impact and generate release notes.

```
specsync release-plan [-json] [-since <ref>] [-until <ref>]
```

## changelog

Generate release notes from changes and commits.

```
specsync changelog [-resolve-refs] [-since <ref>] [-until <ref>]
```

## pr

Check a branch is ready for a pull request, then open one.

```
specsync pr prep [-json]
specsync pr open [-confirm <name>] [-push] [-sync] [-dry-run]
```

`prep` fails on the default branch, a dirty tree, open tasks, an invalid change, a stale branch, unstamped gates
or an oversized diff, and reports an already-open request. `open` refuses a second request and title or body
lines matching `pr.forbid_title` / `pr.forbid_body` (case-insensitive patterns, matched per line); `-push` pushes first through the `save -push` guards, and
`-sync` sets the change to `in-review` and syncs it after the request exists.

## pr-body

Generate correct PR body fragment for a change.

```
specsync pr-body -change <slug>
```

Returns `Part of #N` while work remains, `Closes #N` when complete.

## verify

Verify PR references to their change issues.

```
specsync verify
```

Scans open PRs and warns if missing issue references.

## spinoff

Spin off emergent work from a discovery.

```
specsync spinoff -from <slug> -task <N> [-change <slug>] [-kind bug|task|followup]
specsync spinoff -from <slug> -text "<discovery>" [same flags]
```

`-kind` is recorded in the child's `specsync.yml`; the sync that creates its issue
sets the `Bug` or `Task` issue type when the repo offers it (`kind:<kind>` label
instead only with `-labels`).

## Issue types

New epics and kinded spin-offs get the exactly mapped GitHub issue type
(epic → `Epic`, bug → `Bug`, task/followup → `Task`) when the repo offers it;
no other type is substituted, existing issues are never changed. The kind label
(`type:epic`, `kind:*`) is added only with `-labels` and only without the type.
Override per repo in `openspec/specsync.yml` with `issue_types:` (kind: type
name, `none` per kind or for the whole section) and `kind_labels:`. An issue is
an epic by type, `type:epic` label, or its leading epic marker.

## validate

Validate OpenSpec change structure.

```
specsync validate
```

## audit

Audit changes for structural issues.

```
specsync audit [-json]
```

## audit-tasks

Audit that task status matches code changes (dogfooding).

```
specsync audit-tasks [-json]
```

## trace

Trace dependencies and relationships of a change.

```
specsync trace [-change <slug>] [-json]
```

## install-skill

Install the SpecSync skill.

```
specsync install-skill [--claude-code] [--all] [--profile minimal|docs|full]
```

## agent-help

Get CLI-generated help for commands.

```
specsync agent-help [<command>] [--json]
```

## doctor

Diagnose Claude Code integration and token usage.

```
specsync doctor [claude|install|context|skill] [--json]
```
