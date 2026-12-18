# Tasks

- [x] 1.1 Discovery walks every level below a named root and two below the default root, skipping hidden folders, `node_modules`, `vendor` and `Library` (unless the folder is a clone), and stops at any `.git` entry. Verify: tests with a 3-level tree, a nested linked worktree, clones inside `node_modules`, `vendor` and `Library`, a clone named `vendor`, and the default root's two-level limit.
- [x] 1.2 `overview -json` carries `edges` (`from`, `to`, `kind`, `source`) for the listed rows. Verify: test with blocked-by, epic and closes edges.
- [x] 1.3 README, site and the command's safety text describe the depth rule.
