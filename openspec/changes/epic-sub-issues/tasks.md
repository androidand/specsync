# Tasks: Epic children become native sub-issues

## 1. Attach children as sub-issues
- [ ] 1.1 `Epic` uses the provider's sub-issue capability (`LinkSubIssue` / `IsSubIssue`, extracted from `SliceProjector` into a small shared interface) and skips children already nested
- [ ] 1.2 Remove the unused `SubIssueAttacher` interface
- [ ] 1.3 A child the tracker refuses to nest falls back to the `## Related` backlink, and the result reports it
- [ ] 1.4 A child that already has a different parent is reported and left where it is; specsync never re-parents it
- [ ] 1.5 The fallback backlink adds the epic to the child's existing `## Related` list instead of replacing the list (today `PushRelatedEdit` overwrites it with the epic alone)

## 2. No duplicate Related lists
- [ ] 2.1 With sub-issues available, the epic body has no `## Related` section; without them it keeps today's list
- [ ] 2.2 Attached children get no `## Related` backlink to the epic
- [ ] 2.3 Converging an existing epic removes a `## Related` section left by earlier runs from the epic, and removes only the epic's entry from each attached child's `## Related` (dropping the section when it empties); needs a remove helper, since `UpsertRelatedSection` with no links leaves the body unchanged
- [ ] 2.4 `-dry-run` lists the attaches and the Related removals it would make

## 3. Topology
- [ ] 3.1 `topology` reads a child's native parent first and falls back to the `## Related` scan; the "is it an epic" check is the `issue-types` predicate

## 4. Tests and docs
- [ ] 4.1 Fake-runner tests: attach, already attached, refused-nest fallback, Related cleanup on converge, provider without sub-issues
- [ ] 4.2 Update `agent-help epic`, the specsync skill and `site/features.json` / README where they describe `## Related` on epics
