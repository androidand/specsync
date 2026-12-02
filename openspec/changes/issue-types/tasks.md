## 0. Provider capability
- [ ] 0.1 Optional `WorkProvider` capability: list a container's type names; set and read an item's type. Providers without it keep today's behaviour
- [ ] 0.2 Neutral kind → one type name (exact match, no substitute), from defaults or per-repo config

## 1. Detection
- [ ] 1.1 Query `repository.issueTypes` once per repo per run; cache with the label cache; error or empty → unavailable
- [ ] 1.2 Config: per-repo kind → type-name map (defaults Epic/Bug/Task), kind label names, `none` to never set types

## 2. Write path
- [ ] 2.1 Epic creation (`epic.go`): type `Epic` when offered; `type:epic` only with `-labels` and no Epic type
- [ ] 2.2 Spin-off (`spinoff.go`): bug → `Bug`, task/follow-up → `Task`; `kind:*` only with `-labels` and no matching type
- [ ] 2.3 Set the type via REST `type` on create / GraphQL `updateIssueIssueType` on update; on failure skip with a notice
- [ ] 2.4 On update of an issue in a repo that offers the mapped type: set it and drop the redundant legacy label

## 3. Read path
- [ ] 3.1 Epic predicate (`topology.go` `issueHasLabel(... "type:epic")`): true on matching type, legacy label or the `specsync:change=epic:` body marker (where a child's candidate parent comes from is `epic-sub-issues`)
- [ ] 3.2 Fetch the issue type in the existing issue reads where kind matters

## 4. Tests and docs
- [ ] 4.1 Table test over type offered/not × `-labels` on/off, for epic and spin-off create, matching the proposal's table
- [ ] 4.2 Table test for the read predicate: type only, label only, marker only, none
- [ ] 4.3 Test: type set fails (permission) → skipped with notice, sync continues
- [ ] 4.4 Document detection, mapping, label opt-in and override in the README, `site/features.json` and the specsync skill
