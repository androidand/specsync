# Resolve any identifier to its issue, pull requests, change and worktrees

## Why
Tools find a pull request by the local branch name only, so a checkout whose branch is not the PR head
(a review branch, a renamed branch) finds nothing. Each tool also parses issue and PR references its own
way. One lookup that takes any identifier and returns everything that belongs with it removes both gaps.

## What Changes
- `specsync resolve <id>` (and `specsync.Resolve`) takes a PR or issue number or URL, `owner/repo#N`, a
  branch (including a review branch `<type>/review-<N>-<slug>`), a worktree path, an OpenSpec change
  slug, or words of a title, and returns the issues, pull requests, changes and local worktrees that
  belong together, from GitHub and the local repository.
- Links followed: a PR's head branch and the issues it closes; an issue's closing PRs and the branches
  named `<type>/<N>-…`; a review branch's PR; a change's tracker issue (`.specsync/refs.json`) and its
  worktree; a worktree's branch and the change it names.
- `-json` for tools, `-offline` for local facts only, `-dir` for the repository. Read-only; a failed
  GitHub read is reported in `status`, never fatal.

## Release note
`specsync resolve` finds the issue, pull requests, change and worktrees for any identifier — a number,
URL, branch, review branch, worktree path, change slug or title words.

## Impact
New `resolve.go`, `cmd/specsync/cmd_resolve.go`, README, `site/features.json`, agent-help golden.
