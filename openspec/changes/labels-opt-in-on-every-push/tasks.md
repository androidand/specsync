## 1. Gate
- [ ] 1.1 `desiredLabels()` (github.go): apply the `ManagedLabels` opt-in to caller-passed `item.Labels` too
- [ ] 1.2 Epic creation (`epic.go`) and slice creation (`slices_project.go`) go through the gate
- [ ] 1.3 `managedLabel()` treats `type:*` and `kind:*` as managed, so they are reconciled like `specsync` / `stage:*`

## 2. Readers without labels
- [ ] 2.1 Epic detection (`topology.go`) also accepts the `specsync:change=epic:` body marker
- [ ] 2.2 Slice lookup (`github.go`) tries native sub-issues before the `type:slice` label search

## 3. Tests
- [ ] 3.1 No push path (change, epic, slice, spin-off) adds a label without `-labels`
- [ ] 3.2 With `-labels`, epic and slice keep today's labels
- [ ] 3.3 An epic with no labels is still detected by its marker; a slice with no label is still found
