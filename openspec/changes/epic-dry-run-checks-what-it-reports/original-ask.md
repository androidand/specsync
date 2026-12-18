# An epic dry run reports only what it checked

## Why

`specsync epic -dry-run` reads each child's parent and, when that read fails, still prints
`sub-issue: would attach` (`case err != nil && opts.DryRun`). A real run treats the same error as a
failure. So the preview hides exactly the cases that will go wrong: a reference the tracker cannot
read, an inaccessible repository, a pull request.

It also still announces a new epic as `epic created https://github.com/<owner>/<repo>/issues/0`, the
wording `sync` dropped for its own dry runs in `warn-before-creating-a-duplicate-issue`, and
`$ gh api -X PATCH …/issues/0 -f type=Epic` against the placeholder.

## What

- A dry run reports a child whose parent cannot be read as `cannot check: <reason>`, the same
  classification a real run would make, and exits non-zero when any child could not be checked.
- A new epic in a dry run reads `NEW  no issue exists yet`, as in `sync`, with no `issues/0` URL.
- The summary counts what was checked: attachable, already attached, related, cannot check.

## Non-goals

- Making the dry run write anything.
