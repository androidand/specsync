# An epic's overview lists its GitHub sub-issues

## Why

`specsync overview -epic <ref>` only finds work whose local change links the epic in `links.md` and whose epic carries the `type:epic` label. An epic built in the GitHub UI, with native sub-issues and no specsync links, comes back as "No work found". Seen on 2026-11-30: an epic with 35 sub-issues across 16 repositories returned nothing after 4 minutes, because the command scanned every clone under the root and resolved every cross-link before it filtered.

## What

- With `-epic`, the epic's children come from the tracker: its native sub-issues (`subIssues`, paged), plus its body's checklist entries (`- [ ] owner/repo#N`) for children that cannot be sub-issues. The `type:epic` label is not required when `-epic` names the issue.
- Every child is a row, also one with no local change: issue state, the request that closes it, and, when a clone or worktree holds its branch, the local state.
- Only the children's repositories are scanned, not every clone under the roots. A clone is matched to a child by its origin URL.
- A child whose repository has no local clone still gets a row, from the tracker only.
- A provider error for one repository marks only that repository's rows incomplete and is said once under the output; the rest still print.
- `-table` and `-json` show the same rows.

## Out of scope

- Writing or reconciling sub-issues: `epic-and-subissue-projection` (#2).
- Changing what `overview` without `-epic` scans.
