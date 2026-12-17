# Tasks

- [ ] 1. `start <n>`: pull the issue's change into the new worktree when none is local; dry run says so
- [ ] 2. `start <slug>`: move an untracked change folder from the source checkout into the new worktree; refuse a tracked or partly tracked one
- [ ] 3. `pull -worktree`: run the start hooks (with the same trust rule) when it creates the worktree
- [ ] 4. Tests for each, including a test that fails without each fix
- [ ] 5. README, `docs/flow-verbs.md`, `site/features.json`; `specsync changelog -fail-on-unlinked-commits`
