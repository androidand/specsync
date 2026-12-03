## 1. Gate
- [x] 1.1 `desiredLabels()` (github.go): apply the `ManagedLabels` opt-in to labels a caller asks to add; a caller that only preserves an issue's existing labels (`PushRelatedEdit`, epic.go:249) uses a "leave labels as they are" path (nil desired set skips the label reconcile)
- [x] 1.2 Epic creation (`epic.go`) and slice creation (`slices_project.go`) go through the gate
- [x] 1.3 `managedLabel()` covers only `specsync`, `stage:*`, `priority:*`; a push path's own kind label (`WorkItem.KindLabel`: `type:epic` on the epic push, `type:slice` on the slice push) is managed for that push only (`managedBy()`), and `kind:*` never, so a change sync never removes a `kind:bug` or `type:epic`, and a team's own `type:docs` is never touched
- [x] 1.4 `requestedLabels()` drops only `specsync`, `stage:*` and the item's kind label without the opt-in; `priority:*` passes as before
- [x] 1.5 Dry runs show the label delta: `specsync epic -dry-run` prints labels to add and remove (`PlanLabels`), the slice dry-run names each child's adds and removes, and the dry-run runner reads `issue view` live

## 2. Readers without labels
- [x] 2.1 Epic detection (`topology.go`) also accepts the `specsync:change=epic:` body marker
- [x] 2.2 Slice lookup takes the known parent (`SliceProjector.FindSlice`): marker search, the parent's native sub-issues, then the legacy `type:slice` list and the newest issues (neither uses the search index); a failed sub-issue read is an error, not a miss
- [x] 2.3 A child found but not nested is nested on the next run, and a failed nest is reported as such

## 3. Tests
- [x] 3.1 No push path (change, epic, slice, spin-off) adds a label without `-labels`
- [x] 3.2 With `-labels`, epic and slice keep today's labels
- [x] 3.3 An epic with no labels is still detected by its marker; a slice with no label is still found
- [x] 3.4 A Related edit on a child leaves the child's labels untouched; a team's own `type:docs` label survives a sync
- [x] 3.5 A change sync keeps `kind:bug` and `type:epic` with and without `-labels`; an epic push without `-labels` removes its own `type:epic` and keeps `kind:bug`
- [x] 3.6 A slice child whose nesting failed is not created again when the search index misses it; a failed sub-issue read fails loudly
- [x] 3.7 Epic and slice dry-runs report labels to add and remove
