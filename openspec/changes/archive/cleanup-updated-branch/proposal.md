# Cleanup recognises work merged after a forge branch update

## Why

`specsync cleanup` proves a worktree finished only when its request merged with exactly the local head. GitHub's
"Update branch" adds a merge commit after the last push, so the merged head differs and finished work is never offered
for removal. On a busy repository the request listing with check rollups times out, which drops every request and hides
merged work from `status` and `cleanup`. A top-level `*.tsbuildinfo` file blocks removal although it is only a build
cache.

## What

- A merged request whose head contains the local head proves the work is in the base. specsync checks this locally when
  it has the request head, else reads GitHub's compare API. It is asked only when nothing cheaper proves the work, and
  never for a branch that was reset, whose discarded commits would go with it.
- When the request listing fails with a gateway error or a GraphQL timeout, specsync lists all states without check
  rollups and the open requests with them. If that listing fails too, the open requests' checks are unknown, never
  read as green.
- A top-level `*.tsbuildinfo` file no longer blocks cleanup, like `dist` or `node_modules`.

## Out of scope

- Other forges than GitHub for the compare check.
- Nested build output, which still blocks.

## Release note

`specsync cleanup` recognises work merged after GitHub's "Update branch", keeps listing requests when GitHub times out
on a busy repository, and ignores a top-level `*.tsbuildinfo` file.
