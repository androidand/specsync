# Tasks

## 1. Children

- [ ] 1.1 Read an epic's sub-issues with `gh api graphql` (`subIssues`, paged, cross-repo), and its checklist entries as a fallback; dedupe by repository and number
- [ ] 1.2 Treat the issue named by `-epic` as the epic without the `type:epic` label

## 2. Rows

- [ ] 2.1 Build one row per child: issue state and title, closing request, and local state when a clone or worktree holds its branch
- [ ] 2.2 Scan only the clones whose origin matches a child's repository
- [ ] 2.3 Keep a row for a child with no local clone, marked tracker-only
- [ ] 2.4 Scope provider errors to the repository's rows and report each repository once

## 3. Tests and docs

- [ ] 3.1 Fake-runner tests: sub-issues across repos, checklist fallback, no clone, one repository erroring, no label
- [ ] 3.2 Update the `overview` agent-help and the skill
