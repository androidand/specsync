# Closed issues are not started, and branches are named like the issue

## Why

`start` and `pull` never read the issue's state, so work starts on an issue that was closed or abandoned. The branch
type is always the default even for a bug. Slugs turn letters such as å, ä, ö and é into separators, so
`Översikt för företag` becomes `versikt-f-r-f-retag` and differs from what other tools derive from the same title.

## What

- `start <issue>` and `pull -issue N` refuse a closed issue unless `-force`; `sync` already refuses to write one.
- When `-type` is not given (checked with `fs.Visit`, so an explicit `-type feat` is kept), every command that creates
  a worktree (`start`, `pull -worktree`, `slice start`) uses `fix` when the issue has a label matching `bug` or a title
  starting with `fix`. The inference is one shared step, so the three commands agree.
- The type is `fix` for an issue whose GitHub issue type is Bug, ahead of labels and title. A branch that already
  exists for the change under another type is resumed, not replaced by a second one.
- `slugify` folds Latin letters with diacritics to their base letter (å→a, ö→o, é→e) before replacing other
  characters, so `Översikt` becomes `oversikt`. Existing change folders keep their names: `pull`, `IssueSlug` and
  `spinoff` also try the old unfolded slug. The epic marker `epic:<slug>` does not yet: an epic made before this change
  is not found by `epic -title` and a second one would be created (follow-up, see tasks.md).

## Out of scope

Reopening issues; other trackers' states beyond open and closed; the epic marker lookup (follow-up).

## Release note

`start` and `pull` refuse closed issues unless forced, pick `fix` for bugs, and fold accented letters to their base letter in slugs (`Översikt` → `oversikt`).
