## 0. Provider capability
- [x] 0.1 Optional `KindTyper` capability (`ClassifyKind`): the type a new item of a kind gets, else its kind label under `-labels`; a provider with it sets the type when `Push` creates an item with `WorkItem.Kind`. Reading a type lives in the epic predicate's issue read (3.2), the only reader. Providers without it keep today's behaviour
- [x] 0.2 Neutral kind → one type name (exact match, no substitute), from defaults or per-repo config

## 1. Detection
- [x] 1.1 Query `repository.issueTypes` once per repo per run, cached on the provider; error or empty → unavailable, one notice
- [x] 1.2 Config: per-repo kind → type-name map (defaults Epic/Bug/Task), kind label names, `none` to never set types

## 2. Write path
- [x] 2.1 Epic creation (`epic.go`): type `Epic` when offered; `type:epic` only with `-labels` and no Epic type
- [x] 2.2 Spin-off (`spinoff.go`): read `-kind` again (a no-op since #263) and record it as `kind:` in the child's `specsync.yml`; the sync that creates the child's issue sets bug → `Bug`, task/follow-up → `Task`; `kind:*` only with `-labels` and no matching type
- [x] 2.3 Set the type via the REST `type` field right after create (`PATCH`, so any `gh` version works); on failure skip with a notice, and the kind label instead only with `-labels`. Existing issues are not changed

## 3. Read path
- [x] 3.1 Epic predicate (`topology.go`): add the issue-type check to the label and marker checks from `labels-opt-in-on-every-push` (where a child's candidate parent comes from is `epic-sub-issues`)
- [x] 3.2 Fetch the issue type in the existing issue reads where kind matters (a separate `issueType` read, only when marker and label are absent; a `gh` or server without the field means no type)

## 4. Tests and docs
- [x] 4.1 Table test over type offered/not × `-labels` on/off, for epic and spin-off create, matching the proposal's table
- [x] 4.2 Table test for the read predicate: type only, label only, marker only, none
- [x] 4.3 Test: type set fails (permission) → skipped with notice, sync continues
- [x] 4.4 Document detection, mapping, label opt-in and override in the README, `site/features.json` and the specsync skill
