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
