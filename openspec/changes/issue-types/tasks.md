## 0. Provider capability
- [ ] 0.1 Optional `WorkProvider` capability: list a container's type names; set and read an item's type. Providers without it keep labels
- [ ] 0.2 Neutral kind → ordered preferred type names, resolved against what the container offers; provider-specific fallback (label, or default type where types are mandatory)

## 1. Detection
- [ ] 1.1 Query `repository.issueTypes` once per repo per run; cache with the label cache; error or empty → unavailable
- [ ] 1.2 Config: per-repo kind → type-name map (defaults Epic/Bug/Task), fallback label names, `none` to opt out, and a switch to keep the legacy label alongside the type

## 2. Write path
- [ ] 2.1 Epic creation (`epic.go`): set type `Epic` when offered, else label `type:epic`
- [ ] 2.2 Spin-off (`spinoff.go`): bug → `Bug`, task/follow-up → `Task`, else `kind:*` label
- [ ] 2.3 Set the type via REST `type` on create / GraphQL `updateIssue(issueTypeId)` on update; on failure fall back to the label with a notice
- [ ] 2.4 On update of an issue in a repo that offers the type: set it and drop the redundant legacy label

- [ ] 2.5 Route epic (`epic.go`) and slice (`slices_project.go`) labels through the managed-labels gate in `desiredLabels()`; no caller bypasses `-labels`

## 3. Read path
- [ ] 3.1 Epic check (`topology.go` `issueHasLabel(... "type:epic")`): true on matching type, legacy label or the `specsync:change=epic:` body marker (how children find their parent is the sub-issue change's concern)
- [ ] 3.2 Fetch the issue type in the existing issue reads where kind matters

## 4. Tests and docs
- [ ] 4.1 Table test over the four cases: type offered/not × label present/not, for create and read
- [ ] 4.1b Test: no push path (change, epic, slice, spin-off) adds a label without `-labels`, except a kind label used as the type fallback
- [ ] 4.2 Test: type set fails (permission) → label fallback, sync continues
- [ ] 4.3 Document detection, mapping, fallback and override in the README and the specsync skill
