# Tasks: Epic children become native sub-issues

## 1. Attach children as sub-issues
- [x] 1.1 `Epic` uses the provider's sub-issue capability (`LinkSubIssue` / `IsSubIssue`, extracted from `SliceProjector` into a small shared interface) and skips children already nested. Note: the shared `SubIssueNester` also carries `ParentIssue` (the child's parent URL), since 1.4 needs to know the parent, not just whether it is the epic; `Epic` reads it once per child instead of calling `IsSubIssue` too
- [x] 1.2 Remove the unused `SubIssueAttacher` interface
- [x] 1.3 A child the tracker refuses to nest falls back to the `## Related` backlink, and the result reports it
- [x] 1.4 A child that already has a different parent is reported and left where it is; specsync never re-parents it. Note: such a child gets the `## Related` backlink like a refused one, so it stays connected to the epic
- [x] 1.5 The fallback backlink adds the epic to the child's existing `## Related` list instead of replacing the list (today `PushRelatedEdit` overwrites it with the epic alone). Note: the fix is in `PushRelatedEdit`, so `link`'s issue-reference path also adds instead of replacing

## 2. No duplicate Related lists
- [x] 2.1 With sub-issues available, the epic body has no `## Related` section; without them it keeps today's list. Changed by 5.1: it lists the children that fell back
- [x] 2.2 Attached children get no `## Related` backlink to the epic
- [x] 2.3 `-dry-run` lists the attaches it would make

## 3. Topology
- [x] 3.1 `topology` reads a child's native parent first and falls back to the `## Related` scan; the "is it an epic" check is the `issue-types` predicate

## 4. Tests and docs
- [x] 4.1 Fake-runner tests: attach, already attached, refused-nest fallback, provider without sub-issues
- [x] 4.2 Update `agent-help epic`, the specsync skill and `site/features.json` / README where they describe `## Related` on epics

## 5. Review fixes
- [x] 5.1 With sub-issues, the epic's `## Related` lists the children that fell back, so their link survives the child's own sync (which rebuilds its `## Related` from `links.md`)
- [x] 5.2 `link -dry-run` previews the additive Related edit the real run makes
- [x] 5.3 Only a real refusal (`ErrNestRefused`: limit, cross-repo/org rule, existing parent) falls back; other nesting errors are reported for the child and retried next run
- [x] 5.4 `topology` reads parents with one aliased query per repository after the rows are built, sets `ghDown` when it fails, and a non-epic parent leaves the `## Related` epic in place
- [x] 5.5 Parent and epic URLs compare ignoring case and a trailing slash
- [x] 5.6 Dry run reads parents (the dry-run gh runner lets the read-only parent query through), so it tells already attached, other parent and would attach apart
- [x] 5.7 The Related edit tolerates a heading at body start, CRLF and spacing, keeps blank lines, and treats `owner/repo#N` entries as the same issue
- [x] 5.8 A server whose schema has no `parent` field has no native parents: `topology` falls back to the `## Related` scan without marking gh down or adding a status line, and `epic` links children through `## Related`
- [x] 5.9 `topology` reads a repository's parents (one query) before each row's `## Related` scan, and a link it cannot read (deleted, private) is no epic rather than gh being down
- [x] 5.10 When a child fails for now on an existing epic, the epic's body is left as it is, so a child listed under Related last run stays listed
- [x] 5.11 The dry-run parent read returns gh's output in a `GHError` like a real run; a gh failure without data or errors keeps gh's error; issue numbers in aliased queries are normalised; the Related section ends only at a markdown heading outside fenced code
