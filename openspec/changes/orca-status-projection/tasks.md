# Tasks

- [ ] 1. Stage-to-status map: default, `orca.status_map` override, unknown stage
      and unknown override value rejected at config load with the key named.
- [ ] 2. `orca.status` config key (`off` default, `project`); `specsync doctor
      config` reports a wrong value.
- [ ] 3. Projection function behind an injected Orca runner, like
      `orcaLinkedIssue`: runs `orca worktree set --worktree path:<cwd>
      --workspace-status <id>`; no-op when Orca is absent or the cwd is not a
      workspace; a failing call warns once and never fails the caller.
- [ ] 4. Call it from `set-stage`, `workspace setup` and `workspace archive`
      after the stage is written, only when `orca.status: project`.
- [ ] 5. `workspace status [-all] [-apply]`: lists workspace, change, current and
      wanted status; writes only with `-apply`.
- [ ] 6. Tests with a fake Orca runner for each scenario in the spec; revert the
      projection once and confirm they go red.
- [ ] 7. Docs: `agent-help`, `docs/` example config, CHANGELOG.
- [ ] 8. `openspec validate orca-status-projection --strict`; project gates.
