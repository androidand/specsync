# Tasks: Epic children become native sub-issues

## 1. Attach children as sub-issues
- [x] 1.1 `Epic` uses the provider's sub-issue capability (`LinkSubIssue` / `IsSubIssue`, extracted from `SliceProjector` into a small shared interface) and skips children already nested. Note: the shared `SubIssueNester` also carries `ParentIssue` (the child's parent URL), since 1.4 needs to know the parent, not just whether it is the epic; `Epic` reads it once per child instead of calling `IsSubIssue` too
- [x] 1.2 Remove the unused `SubIssueAttacher` interface
- [x] 1.3 A child the tracker refuses to nest falls back to the `## Related` backlink, and the result reports it
- [x] 1.4 A child that already has a different parent is reported and left where it is; specsync never re-parents it. Note: such a child gets the `## Related` backlink like a refused one, so it stays connected to the epic
- [x] 1.5 The fallback backlink adds the epic to the child's existing `## Related` list instead of replacing the list (today `PushRelatedEdit` overwrites it with the epic alone). Note: the fix is in `PushRelatedEdit`, so `link`'s issue-reference path also adds instead of replacing

## 2. No duplicate Related lists
- [x] 2.1 With sub-issues available, the epic body has no `## Related` section; without them it keeps today's list
- [x] 2.2 Attached children get no `## Related` backlink to the epic
- [x] 2.3 `-dry-run` lists the attaches it would make

## 3. Topology
- [x] 3.1 `topology` reads a child's native parent first and falls back to the `## Related` scan; the "is it an epic" check is the `issue-types` predicate

## 4. Tests and docs
- [x] 4.1 Fake-runner tests: attach, already attached, refused-nest fallback, provider without sub-issues
- [x] 4.2 Update `agent-help epic`, the specsync skill and `site/features.json` / README where they describe `## Related` on epics
