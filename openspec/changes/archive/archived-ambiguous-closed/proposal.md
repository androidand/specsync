# A sync does not fail on an archived change whose duplicate issues are all closed

## Why

When two issues carry the same change marker, sync refuses to pick one (`ambiguous marker`) so it never writes to the
wrong issue. Duplicates made by older versions are often history: the change is archived and both issues are closed.
Sync still fails on them, so a full `specsync` run (and a CI job that runs it) fails on every push until someone binds
each old change by hand, which a fresh CI checkout cannot remember anyway.

## What

- An archived change whose marker is carried by several issues, all of them closed, is skipped with a note naming the
  issues; nothing is written, and the run does not fail on it.
- Any open candidate, or an active change, keeps failing with `ambiguous marker` as today.
- `-dry-run` prints the same note.

## Out of scope

Closing, editing or relabelling duplicate issues.

## Release note

A sync no longer fails on an archived change whose duplicate issues are all closed; it skips it with a note.
