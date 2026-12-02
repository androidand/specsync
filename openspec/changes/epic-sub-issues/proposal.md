# Epic children become native sub-issues

## Why

`specsync epic` lists its children in a `## Related` section on the epic and adds a `## Related` backlink to each child. On a tracker with native sub-issues that is a second, hand-rolled copy of a hierarchy the tracker already shows, and it is the only one specsync writes: the epic ends up with zero sub-issues.

The capability already exists. Slice projection nests slice issues under their change's issue through `SliceProjector.LinkSubIssue` / `IsSubIssue`, which `GitHubProvider` implements. `epic` instead checks for a separate `SubIssueAttacher` interface that no provider implements, so it always falls back to `## Related`.

## What

- `epic` attaches each child as a native sub-issue of the epic through the provider's existing sub-issue capability (`LinkSubIssue`, skipping children `IsSubIssue` already reports), and drops the unused `SubIssueAttacher` seam.
- When sub-issues are available, neither the epic nor its children get a `## Related` section. Converging an existing epic removes the `## Related` section earlier runs wrote, on the epic and on each attached child.
- `## Related` stays the fallback for a provider without sub-issues, and for a child the tracker refuses to nest (for example across organisations); the run reports which children fell back.
- `topology` finds a child's epic from the child's native parent first, and only then from a `## Related` link. Whether that parent is an epic is decided by the predicate from the `issue-types` change.

## Out of scope

- Epic labels and issue types (`type:epic`, setting the Epic issue type): the `issue-types` change.
- A `## Parent` edge in `links.md` and two-way reconcile of parent edges: `epic-and-subissue-projection`.
- Removing the `--label type:slice` fallback in `Find`: it stays for slice issues created before markers were searchable; `issue-types` decides whether new slices still carry the label.

## Release note

`specsync epic` now attaches its children as native sub-issues instead of listing them in a `## Related` section.
