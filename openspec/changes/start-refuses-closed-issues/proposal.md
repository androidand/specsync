# `start` and `pull` refuse closed issues and name branches like the issue

## Why

`start` and `pull` never read the issue's state, so work starts on an issue that was closed or abandoned. The branch
type is always the default even for a bug. Slugs turn letters such as å, ä, ö and é into separators, so
`Översikt för företag` becomes `versikt-f-r-f-retag` and differs from what other tools derive from the same title.

## What

- `start <issue>` and `pull -issue N` refuse a closed issue unless `-force`; `sync` already refuses to write one.
- Without `-type`, `start` uses `fix` when the issue has a label matching `bug` or a title starting with `fix`.
- `slugify` folds Latin letters with diacritics to their base letter (å→a, ö→o, é→e) before replacing other
  characters, so `Översikt` becomes `oversikt`. Existing change folders keep their names.

## Out of scope

Reopening issues; other trackers' states beyond open and closed.

## Release note

`start` and `pull` refuse closed issues unless forced, pick `fix` for bugs, and keep accented letters in slugs.
