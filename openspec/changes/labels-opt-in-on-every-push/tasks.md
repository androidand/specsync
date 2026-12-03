## 1. Gate
- [x] 1.1 Epic creation (`epic.go`) and slice creation (`slices_project.go`) pass `specsync` and `type:epic` / `type:slice` as `Labels` only with `-labels`, else no labels
- [x] 1.2 `WorkItem.KeepLabels`: an existing issue skips the label reconcile and `EnsureLabels`; epics, slices and the Related edit (`PushRelatedEdit`) set it
- [x] 1.3 `managedLabel()` stays `specsync`, `stage:*`, `priority:*`; a change push's label behaviour is unchanged
- [x] 1.4 `specsync epic -labels`; `specsync epic -dry-run` prints a new epic's labels, and the slice dry-run names a new child's labels with `-labels`

## 2. Readers without labels
- [x] 2.1 Epic detection (`topology.go`) also accepts the leading `specsync:change=epic:` body marker
- [x] 2.2 Slice lookup takes the known parent (optional `SliceFinder.FindSlice`, else `Find`): marker search, the parent's native sub-issues (skipped without a parent URL), then the legacy `type:slice` list; a failed sub-issue read is an error, not a miss
- [x] 2.3 A child found but not nested is nested on the next run
- [x] 2.4 Drop the dead `kindLabel` / `SpinoffResult.Label`; `spinoff -kind` is accepted and ignored

## 3. Tests
- [x] 3.1 No create path (change, epic, slice, spin-off) adds a label without `-labels`
- [x] 3.2 With `-labels`, a new epic gets `specsync` and `type:epic`, a new slice `specsync` and `type:slice`
- [x] 3.3 An existing epic or slice keeps exactly its labels, labelled or not, with and without `-labels`, and no label is created
- [x] 3.4 An epic with no labels is still detected by its marker; a slice with no label is still found
- [x] 3.5 A Related edit on a child leaves the child's labels untouched; a change sync keeps `type:docs`, `type:epic` and `kind:bug`
- [x] 3.6 A slice child whose nesting failed is nested on the next run and later found through the parent's sub-issues when the search index misses it; a failed sub-issue read fails loudly; a parent without a URL falls through
- [x] 3.7 Epic and slice dry-runs name a new issue's labels only with `-labels`
