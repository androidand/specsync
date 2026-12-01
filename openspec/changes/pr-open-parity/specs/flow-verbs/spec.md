## ADDED Requirements

### Requirement: PR prep refuses states a request cannot come from
`specsync pr prep` SHALL fail when the head is the default branch, when an open pull request already exists for the
head branch, or when `validate` fails for the matched change, and SHALL name the failing check.

#### Scenario: On the default branch
- **WHEN** `pr prep` runs on `main` with a clean tree
- **THEN** it fails the `branch` check instead of reporting ready

#### Scenario: A request is already open
- **WHEN** the branch already has an open pull request
- **THEN** `pr prep` fails the `request` check and prints its URL

### Requirement: PR text rules
`specsync pr open` SHALL refuse a title or body that matches a pattern in `pr.forbid_title` or `pr.forbid_body`, before
pushing or creating anything, and SHALL name the matching line.

#### Scenario: A body with a forbidden line
- **WHEN** `pr.forbid_body` lists `^Generated with` and the body has that line
- **THEN** `pr open` refuses, names the line, and creates nothing

### Requirement: Push and sync around open
`specsync pr open -push` SHALL push the branch through the same guards as `save -push` before creating the request,
and `-sync` SHALL sync the change and set its stage to `in-review` after the request exists.

#### Scenario: Unpushed branch with -push
- **WHEN** the branch has no upstream and `-push` is given
- **THEN** `pr open` pushes it with an upstream, then creates the request
