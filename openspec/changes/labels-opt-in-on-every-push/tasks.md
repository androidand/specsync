## 1. Gate
- [x] 1.1 `desiredLabels()` (github.go): apply the `ManagedLabels` opt-in to labels a caller asks to add (`requestedLabels()` drops `specsync`, `stage:*` and the item's `KindLabel` without it; `priority:*` passes as before)
- [x] 1.2 Epic creation (`epic.go`) and slice creation (`slices_project.go`) go through the gate; both set `KeepLabels`, so an existing epic or slice skips the label reconcile, as does the Related edit (`PushRelatedEdit`)
- [x] 1.3 `managedLabel()` stays `specsync`, `stage:*`, `priority:*`; a change push's label behaviour is unchanged
- [x] 1.4 `specsync epic -labels`; `specsync epic -dry-run` prints a new epic's labels, and the slice dry-run names a new child's labels with `-labels`

## 2. Readers without labels
- [x] 2.1 Epic detection (`topology.go`) also accepts the leading `specsync:change=epic:` body marker
- [x] 2.2 Slice lookup takes the known parent (`SliceProjector.FindSlice`): marker search, the parent's native sub-issues, then the legacy `type:slice` list and the newest issues (neither uses the search index); a failed sub-issue read is an error, not a miss
- [x] 2.3 A child found but not nested is nested on the next run, and a failed nest is reported as such

## 3. Tests
- [x] 3.1 No create path (change, epic, slice, spin-off) adds a label without `-labels`
- [x] 3.2 With `-labels`, a new epic gets `specsync` and `type:epic`, a new slice `specsync` and `type:slice`
- [x] 3.3 An existing epic or slice keeps exactly its labels, labelled or not, with and without `-labels`
- [x] 3.4 An epic with no labels is still detected by its marker; a slice with no label is still found
- [x] 3.5 A Related edit on a child leaves the child's labels untouched; a change sync keeps `type:docs`, `type:epic` and `kind:bug`
- [x] 3.6 A slice child whose nesting failed is not created again when the search index misses it; a failed sub-issue read fails loudly
- [x] 3.7 Epic and slice dry-runs name a new issue's labels only with `-labels`
