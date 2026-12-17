## 1. Change sync
- [x] 1.1 Without `ManagedLabels`, a change sync adds and removes no `specsync` / `stage:*`; with it, today's add/remove
- [x] 1.2 `priority:*` with or without `ManagedLabels`: the change's priority replaces any other `priority:*`; no priority in the change → `priority:*` untouched
- [x] 1.3 Tests: plain sync keeps `specsync`, `stage:active` and a hand-set `priority:1` when the change has no priority; change priority 2 over `priority:1` → `priority:2`; with `-labels` the reconcile runs as today

## 2. Archive
- [x] 2.1 `archive -labels` flag; `spec:archived` is applied only with it
- [x] 2.2 Tests: archive without `-labels` makes no label call; with `-labels` adds `spec:archived`

## 3. Docs
- [x] 3.1 README labels paragraph, agent-help golden, specsync skill reference
