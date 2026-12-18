# Overview from any folder, with its dependency edges

## Why

- `overview` finds clones only two levels below a root, so a folder holding several workspaces misses clones.
- `overview -json` drops the relations it already computes, so a tool ordering the work must rebuild them.

## What Changes

- Discovery walks every level below a root given by `-root` or `SPECSYNC_ROOTS`; the default root (which may be the
  home folder) stays two levels deep. It skips hidden folders, `node_modules`, `vendor` and `Library` unless that
  folder is itself a clone.
- It stops at any `.git` entry: a clone is listed, a linked worktree is found through its clone.
- `overview -json` carries `edges`: the relations of the listed rows, each `{from, to, kind, source}`.

## Impact

- `workspace.go`, `overview.go`, the `overview` safety text, README and site.
- `cleanup` shares the discovery, so it also sees deeper clones.
- Replaces "depth 2" in `work-relations-and-overview`. The root still bounds the walk.

## Release Notes

`overview` and `cleanup` find clones at any depth below a named root, and `overview -json` lists the edges between its rows.
