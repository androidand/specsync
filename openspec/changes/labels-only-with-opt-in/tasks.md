## 1. Change sync
- [ ] 1.1 Without `ManagedLabels`, an update of an existing change issue skips the label reconcile (labels untouched); a create adds no managed labels; with `ManagedLabels`, today's add/remove
- [ ] 1.2 Tests: existing issue with `specsync`, `stage:active` and a hand-set `priority:1` keeps all three after a plain sync; with `-labels` the reconcile runs as today

## 2. Archive
- [ ] 2.1 `archive -labels` flag; `spec:archived` is applied only with it
- [ ] 2.2 Tests: archive without `-labels` makes no label call; with `-labels` adds `spec:archived`

## 3. Docs
- [ ] 3.1 README labels paragraph, agent-help golden, specsync skill reference
