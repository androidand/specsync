## 1. Gate
- [x] 1.1 `desiredLabels()` (github.go): apply the `ManagedLabels` opt-in to labels a caller asks to add; a caller that only preserves an issue's existing labels (`PushRelatedEdit`, epic.go:249) uses a "leave labels as they are" path (nil desired set skips the label reconcile)
- [x] 1.2 Epic creation (`epic.go`) and slice creation (`slices_project.go`) go through the gate
- [x] 1.3 `managedLabel()` treats exactly the labels specsync writes as managed (`type:epic`, `type:slice`, `kind:bug`, `kind:task`, `kind:followup`), no prefix match, so a team's own `type:feature` / `type:docs` are never removed by `labelDelta()`

## 2. Readers without labels
- [x] 2.1 Epic detection (`topology.go`) also accepts the `specsync:change=epic:` body marker
- [x] 2.2 Slice lookup (`github.go`) tries native sub-issues before the `type:slice` label search

## 3. Tests
- [x] 3.1 No push path (change, epic, slice, spin-off) adds a label without `-labels`
- [x] 3.2 With `-labels`, epic and slice keep today's labels
- [x] 3.4 A Related edit on a child leaves the child's labels untouched; a team's own `type:docs` label survives a sync
- [x] 3.3 An epic with no labels is still detected by its marker; a slice with no label is still found
