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
- `slugify` folds Latin letters with diacritics to their base letter (å→a, ö→o, é→e) before replacing other
  characters, so `Översikt` becomes `oversikt`. Existing identities keep resolving: change folders keep their names, and
  every lookup that compares a slug derived from a title (the epic marker `epic:<slug>`, `IssueSlug`, `pull`) also tries
  the old unfolded slug, so an epic created before this change is found, not duplicated.

## Out of scope

Reopening issues; other trackers' states beyond open and closed.

## Release note

`start` and `pull` refuse closed issues unless forced, pick `fix` for bugs, and fold accented letters to their base letter in slugs (`Översikt` → `oversikt`).
