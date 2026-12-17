# Upgrading specsync updates the skill it installed

## Why

`install-skill` treats any installed `SKILL.md` that differs from the new text as a local override and skips it. After
an upgrade the installed file is the previous release's text, so every upgrade leaves the old skill in place, and
`-drift` calls it `drifted`. Only `-rollback` replaces it, and that also overwrites real local edits.

## What

- `install-skill` records a hash of the file it writes next to it. A file that still matches that record is specsync's
  own copy and is replaced on install; a file that differs from it was edited and is kept, as today.
- `-drift` reports such an unedited older copy as `outdated`, not `drifted`.
- A file with no record keeps today's behaviour (kept; `-rollback` replaces it), so existing edits are never lost.

## Out of scope

Merging local edits into a new skill version.

## Release note

Upgrading specsync now updates the skill files it installed, while still keeping ones you edited.
