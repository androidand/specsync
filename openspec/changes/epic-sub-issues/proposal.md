# Epic children become native sub-issues

## Why

`specsync epic` lists its children in a `## Related` section and adds a backlink to each child. On a tracker with
native sub-issues that duplicates a hierarchy the tracker already shows, and the epic itself has no sub-issues.

Slices already nest under their change through the provider's sub-issue capability. `epic` checks a different
interface that no provider implements, so it always falls back to `## Related`.

## What

- `epic` attaches each child as a native sub-issue through the same capability slices use. It skips children that
  are already attached and never re-parents a child that has another parent.
- With sub-issues, the epic gets no `## Related` section and its children get no backlink to it. The epic's body is
  regenerated on every sync as today; children's existing sections are left alone.
- `## Related` stays the fallback when a provider has no sub-issues or refuses to nest a child. The run reports
  which children fell back.
- `topology` finds a child's epic through its native parent first, then through `## Related`.

## Out of scope

- Issue types and epic labels (`issue-types`).
- A parent edge in `links.md` with two-way reconcile (`epic-and-subissue-projection`).

## Release note

`specsync epic` attaches its children as native sub-issues instead of listing them in a `## Related` section.
