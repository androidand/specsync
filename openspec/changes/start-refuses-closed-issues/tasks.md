# Tasks

- [x] 1.1 Issue state read in `pull` and `start <issue>` (from the tracker, not only the ref cache); refusal with `-force`; tests
- [x] 1.2 Type inference from labels and title only when `-type` was not set (`fs.Visit`), shared by `start`, `pull -worktree` and `slice start`; tests incl. explicit `-type feat` on a bug issue stays `feat`
- [x] 1.3 `slugify` folds diacritics (NFKD, drop combining marks); tests incl. `IssueSlug`; existing folders unchanged
- [ ] 1.3b Slug lookups (epic marker `epic:<slug>` in `epic.go`, `IssueSlug`, `pull`) also match the old unfolded slug; test that re-running `epic -title Översikt` finds the epic made with `epic:versikt`
- [x] 1.4 README, `site/features.json`

## Notes

- 1.1: `start` refuses a closed issue for both `start <issue>` and `start <slug>` of a linked change, since both
  would start work on it. An issue that cannot be read (no `gh`, offline) is warned about, not refused.
- 1.2: `pull -worktree` and `slice start` have no `-type` flag yet (that is `one-worktree-path`), so they always infer.
- 1.3: no NFKD library: the module has no dependencies, and NFKD leaves ø, æ, ß and ł alone. `slugify` folds
  precomposed Latin letters through a small table and drops combining marks (U+0300–U+036F and other Mn), which covers
  decomposed input.
- 1.3b: `IssueSlug` and `pull` are done (they keep a change folder with the old slug that is linked to the issue). The
  `epic.go` part is not done; it is left for a follow-up because `epic.go` is being changed in parallel. The edit: in
  `Epic()`, when `Find("epic:"+slugify(title))` returns nil, also `Find("epic:"+unfoldedSlug(title))` and, if found,
  keep that old slug for the push, so no second epic is created and the marker is not rewritten; plus the test above.
