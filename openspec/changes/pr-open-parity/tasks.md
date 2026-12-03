# Tasks

- [ ] 1.1 `pr prep`: `branch` check (not the default branch), `request` info (open request reported, `open` refuses a second), `valid` check (`validate` of the matched change; n/a when none matches); JSON and tests
- [ ] 1.2 `pr.forbid_title` / `pr.forbid_body` in `specsync.yml`, checked by `open` on the given or generated text; `doctor config` validates them; tests
- [ ] 1.3 `pr open -push` through `PushGuards`; tests for a new branch, an existing request and the default branch
- [ ] 1.4 `pr open -sync`: scoped sync, then stage `in-review`; failure reported after the request exists, not before; tests
- [ ] 1.5 README, `site/features.json`, skill text
