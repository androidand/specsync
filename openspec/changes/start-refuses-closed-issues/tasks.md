# Tasks

- [x] 1.1 Issue state read in `pull` and `start <issue>` (from the tracker, not only the ref cache); refusal with `-force`; tests
- [x] 1.2 Type inference from labels and title only when `-type` was not set (`fs.Visit`), shared by `start`, `pull -worktree` and `slice start`; tests incl. explicit `-type feat` on a bug issue stays `feat`
- [x] 1.3 `slugify` folds diacritics (NFKD, drop combining marks); tests incl. `IssueSlug`; existing folders unchanged
- [x] 1.3b Slug lookups (`IssueSlug`, `pull`, `spinoff`) also match the old unfolded slug
- [ ] 1.3c Follow-up, blocked: the epic marker `epic:<slug>` in `epic.go` also matches the old unfolded slug; test that re-running `epic -title Översikt` finds the epic made with `epic:versikt` (epic.go is being changed in parallel)
- [x] 1.4 README, `site/features.json`
- [x] 1.5 Review fixes: `workspace setup` pulls a closed linked issue; `pull -worktree` names the worktree from the main checkout's spec so it matches the pulled folder; the old linked folder wins over a folded one; an existing branch of another type is resumed; the GitHub issue type Bug gives `fix`; Romanian, Vietnamese, ŋ and ĳ fold
- [x] 1.6 Second review: `pull -worktree` without `-change` keeps pull's own collision rule (a free `-2` name); a GitHub Enterprise Server without issue types is retried without the field; a branch of another type that exists only on origin is resumed, tracking itself; tests

## Notes

- 1.1: `start` refuses a closed issue for both `start <issue>` and `start <slug>` of a linked change, since both
  would start work on it. An issue that cannot be read (no `gh`, offline) is warned about, not refused.
- 1.2: `pull -worktree` and `slice start` have no `-type` flag yet (that is `one-worktree-path`), so they always infer.
- 1.3: no NFKD library: the module has no dependencies, and NFKD leaves ø, æ, ß and ł alone. `slugify` folds
  precomposed Latin letters through a small table and drops combining marks (U+0300–U+036F and other Mn), which covers
  decomposed input.
- 1.3b: `IssueSlug` and `pull` keep a change folder with the old slug that is linked to the issue; `spinoff` refuses a
  child whose old slug folder exists.
- 1.3c (known gap, blocked): until it lands, `epic -title` with an accented title creates a second epic next to one made
  before folding. The edit: in `Epic()`, when `Find("epic:"+slugify(title))` returns nil, also
  `Find("epic:"+unfoldedSlug(title))` and, if found, keep that old slug for the push, so the marker is not rewritten.
- 1.5: `workspace setup` passes `Force` to the pull, since the workspace was made from that issue on purpose. The issue
  type comes from the same `gh issue view` call (`issueType`); a gh too old for that field is retried without it. An
  issue type other than Bug falls through to labels and title. `ResumeBranch` resumes an existing branch of any
  conventional type, also when `-type` was given. Letters outside the fold table (other scripts) still separate words.
- 1.6: `pull -worktree` derives the name only to place the worktree; the pull itself gets `-change` only when the user
  passed it, so a hand-written change with that name is never overwritten (the issue lands in `<slug>-2`, and the
  worktree keeps the derived name). The issue type is retried without the field on gh's `Unknown JSON field` and on the
  server's "Field 'issueType' doesn't exist". A branch resumed from origin is created with `--track` to itself.
