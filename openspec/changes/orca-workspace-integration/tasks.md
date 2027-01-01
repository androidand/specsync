# Tasks

- [x] 1. Tests with a fake Orca: managed, unmanaged, unreachable, refused; revert once and watch them go red
- [x] 2. `ApplyCleanup` removes an Orca-managed worktree through Orca, else with git
- [x] 3. The dry run steps name the Orca removal; `cleanup` passes the resolved Orca CLI and documents it in its safety notes
- [x] 4. README, `site/features.json`; gates and `specsync changelog -fail-on-unlinked-commits`
- [x] 5. Leave the worktree when Orca times out; pin that a refusal stays final with -assume-no-sessions
