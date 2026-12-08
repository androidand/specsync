# Tasks

- [x] 1.1 `pr prep`: `branch` check (not the default branch), `request` info (open request reported, `open` refuses a second), `valid` check (`validate` of the matched change; n/a when none matches); JSON and tests
- [x] 1.2 `pr.forbid_title` / `pr.forbid_body` in `specsync.yml`, checked by `open` on the given or generated text; `doctor config` validates them; tests
- [x] 1.3 `pr open -push` through `PushGuards`; tests for a new branch, an existing request and the default branch
- [x] 1.4 `pr open -sync`: stage `in-review`, then scoped sync; failure reported after the request exists, not before; tests
- [x] 1.5 README, `site/features.json`, skill text

## Notes

- 1.4: the stage is set before the sync, not after: the stage lives in local metadata and only reaches the issue through
  a sync, so setting it afterwards would leave the issue showing the old stage.
- 1.2: the built-in default applies every `save.forbid_trailers` entry to the body, not only `Co-Authored-By`.
- `pr open -sync` does not commit the stage file: a pull request already exists, and a commit would need a push that
  notifies reviewers. When `.specsync/metadata.json` is tracked, it says the file changed and must be committed.
- The `branch` check also fails when the branch is the pull request's base (`-base`), so `-push` cannot push first.
- The `request` check is `skipped` (not failing) when the lookup fails; `gh pr create` still refuses a duplicate.
