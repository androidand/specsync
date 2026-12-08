# Tasks

## 1. Children

- [x] 1.1 Read an epic's sub-issues with `gh api graphql` (`subIssues`, paged, cross-repo), and its checklist entries as a fallback; dedupe by repository and number. Note: the reader is `GitHubProvider.SubIssues`, which also serves slice lookup (`subIssueMarkers`) now; `epic-sub-issues` reads parents, not children, so there was no children reader to reuse
- [x] 1.2 Treat the issue named by `-epic` as the epic without the `type:epic` label. Note: needs `owner/repo#N` or a URL; a bare `#N` names no repository and keeps today's local scan

## 2. Rows

- [x] 2.1 Build one row per child: issue state and title, closing request, and local state when a clone or worktree holds its branch
- [x] 2.2 Scan only the clones whose origin matches a child's repository
- [x] 2.3 Keep a row for a child with no local clone, marked tracker-only
- [x] 2.4 Scope provider errors to the repository's rows and report each repository once

## 3. Tests and docs

- [x] 3.1 Fake-runner tests: sub-issues across repos, checklist fallback, no clone, one repository erroring, no label
- [x] 3.2 Update the `overview` agent-help and the skill

## 4. Review fixes

- [x] 4.1 Also scan the epic's own repository and any clone whose `links.md` names the epic (found by reading the files, without a topology scan)
- [x] 4.2 Checklist children are read with one aliased query per repository; an issue GitHub cannot return leaves only its own row blank, and only a failed query marks the repository
- [x] 4.3 Reuse the request listings the join already read; a failing repository is named once; repository keys are lower case
- [x] 4.4 An unreadable epic body keeps the sub-issues, skips the checklist with a status line, and keeps the narrow scan
- [x] 4.5 `SubIssues` keeps readable children when GitHub answers partially, skipping null or numberless nodes with a note
- [x] 4.6 The checklist skips fenced code blocks and accepts issue URLs and a bare `#N` in the epic's repository
- [x] 4.7 Tests: unreadable sub-issues or body, branch-number matching, `-state=off` with `owner/repo#N`
- [x] 4.8 A sub-issue in the provider's own repository keeps the configured provider key, whatever case GitHub spells it in
- [x] 4.9 A tracker whose schema has no `subIssues` lists the epic's checklist with one note that does not mark the result incomplete; slice lookup skips the sub-issue read there
- [x] 4.10 Checklist repositories are keyed in lower case; a later sub-issue page that fails keeps the pages read with a note; a failed listing never replaces a good one, and a provider that cannot list requests counts as listed
- [x] 4.11 Coordination member stores: not looked at, by design. `overview` joins each clone with coordination off (`CollectWorkRows`), so a member store's changes are found as clones under the roots, which `linksNameEpic` already reads
