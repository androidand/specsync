# Tasks

- [x] 1.1 `addBlockedBy` / `removeBlockedBy` send `blockingIssueId`; test pins the input field names
- [x] 1.2 Read dependencies from `Issue.blockedBy` / `Issue.blocking`; test that the query avoids `issueDependenciesSummary`
- [x] 1.3 `DepSync` passes node ids for both ends, including the `## Blocks` inverse edge; blocking edges are not blocked-by edges; tests
- [x] 1.4 `sync` reports dependency edges and failures, exits non-zero on a failure; `-dry-run` lists the edges; tests
- [x] 1.5 A real `sync -change` recreates a removed cross-repo edge
