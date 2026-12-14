# Finding a change's issue on GitHub searches for its exact marker

## Why

To find the issue that carries a change's marker, sync searches GitHub for `specsync:change=<slug> in:body`. Unquoted,
GitHub splits the slug into words, so a slug made of common words (`sync-design-notes`) matches dozens of unrelated
issues. When the results fill the page, sync cannot tell whether an issue past the page carries the marker, and it
refuses to treat an archived change's duplicate issues as all closed. The run fails, even though only two closed
issues carry that marker.

## What

- The GitHub marker search always quotes `specsync:change=<slug>`, as it already does for epic and slice slugs, so it
  returns only issues whose body carries that exact phrase.
- The marker in the issue body stays the proof; the search is still only a hint.
- Removes `openspec/changes/change-status-cli/`, a stale copy of the change archived as
  `archive/2026-07-25-change-status-cli` that an old merge brought back. The exact search finds all three of its closed
  issues, and as an active change it would fail every sync.

## Out of scope

The MCP provider's `findQuery` template stays user config; only its documented GitHub example quotes the slug.

## Release note

Sync finds a change's issue on GitHub by its exact marker, so a slug made of common words no longer fails the run.
