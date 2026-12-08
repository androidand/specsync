# PR checks cover what wrappers had to check themselves

## Why

Tools that wrap specsync still run their own PR step, because `pr prep` and `pr open` leave out checks they need.
`pr prep` reports "ready" on the default branch and when a pull request is already open. Neither verb runs
`validate`. `open` has no rules for the title or body, so attribution lines and per-commit lists get through. It
refuses an unpushed branch but cannot push it. After it creates the request, the change's stage still says active.

## What

- `pr prep` fails on the default branch and when `validate` fails for the matched change (the `valid` check is n/a
  when no change matches, e.g. a repository without OpenSpec). An already-open pull request is reported as
  information, so `prep` can be re-run after review fixes; `pr open` refuses to create a second request.
- `pr.forbid_body` and `pr.forbid_title`: lists of patterns (case-insensitive) that `open` refuses, naming the line.
  Built-in default: a `Co-Authored-By:` trailer is refused when it appears in `save.forbid_trailers`.
- `pr open -push` pushes the branch first, through the same guards as `save -push`.
- `pr open -sync` syncs the change and sets its stage to `in-review` after the request is created.

## Out of scope

Running gates from `pr`; reviewers and labels; taking `pr.*` from the user config (#251).

## Release note

`pr prep` refuses the default branch and an invalid change and reports an already-open request; `pr open` can refuse title and
body patterns, push first with `-push`, and mark the change in review with `-sync`. `pr prep -json` gains a `branch` check
(listed first), `valid` and `request` checks, and the status `info`; `passed` stays the field to read.
