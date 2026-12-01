# Tasks

- [x] 1.1 `LoadWays` takes each `worktrees` key the repository leaves out from the user config; hooks never come from the user config
- [x] 1.2 Tests: applied without a repo section, repo keys win key by key, no user config keeps the defaults, `default-store` still read, path resolves per repo
- [x] 1.3 Tests run against an empty user config, so a developer's own file cannot change them
- [x] 1.4 `pull -worktree` names the worktree with the slug the pull derives; test that both agree
- [x] 1.5 README and `site/features.json` describe the user default
