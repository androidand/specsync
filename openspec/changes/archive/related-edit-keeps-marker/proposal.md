# Linking to an issue keeps its identity marker

## Why

`link` with an issue reference, and `epic` for a child that is not a local change, add the other issue to the target's
`## Related` section. The edit strips the target's identity marker and writes back `<!-- specsync:change= -->`. When the
target belongs to a change synced from another checkout or repository, its identity is gone: a later sync of that change
cannot find the issue and would open a duplicate, and `changelog -resolve-refs` no longer binds commits to it, so CI fails
on a fresh checkout.

## What

- A related-link edit on an issue whose local change is unknown keeps the marker the issue already carries.
- An issue without a marker gets none from the edit: an empty marker is never written.
- An empty marker in a body counts as no marker.

## Out of scope

Rewriting issues that already lost their marker; `specsync adopt -change <slug> -issue <n>` restores one.

## Release note

`link` and `epic` no longer erase the identity marker of an issue they add a related link to.
