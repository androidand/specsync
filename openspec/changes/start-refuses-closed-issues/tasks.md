# Tasks

- [ ] 1.1 Issue state read in `pull` and `start <issue>` (from the tracker, not only the ref cache); refusal with `-force`; tests
- [ ] 1.2 Type inference from labels and title only when `-type` was not set (`fs.Visit`), shared by `start`, `pull -worktree` and `slice start`; tests incl. explicit `-type feat` on a bug issue stays `feat`
- [ ] 1.3 `slugify` folds diacritics (NFKD, drop combining marks); tests incl. `IssueSlug`; existing folders unchanged
- [ ] 1.3b Slug lookups (epic marker `epic:<slug>` in `epic.go`, `IssueSlug`, `pull`) also match the old unfolded slug; test that re-running `epic -title Översikt` finds the epic made with `epic:versikt`
- [ ] 1.4 README, `site/features.json`
