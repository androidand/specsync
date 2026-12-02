# Design

## Type versus label

Trackers that have both converge on one rule: the **type** is the single,
exclusive answer to "what kind of work is this?", and **labels** carry every
other, multi-valued dimension (area, priority, status, team). A type is set once
per item and drives hierarchy, forms and boards; labels are free tagging. specsync
follows that rule: it puts its *kind* in the type when the tracker offers the
exactly mapped one, and keeps labels for what is not a kind (`specsync`,
`spec:archived`, `stage:*`).

Consequences:

- A type is never guessed. Type names carry each team's own meaning (an `Epic`
  type may be described as a *Feature*), so specsync matches the mapped name
  exactly and uses another type only when config says so.
- A kind label is a managed label like any other: added only under the
  `-labels` opt-in, and then only when the type is missing. Never a second copy
  of a type.
- Change requests (pull/merge requests) have no type on GitHub, so their
  classification stays on labels.

## Tracker model

specsync's kinds are provider-neutral: `epic`, `task`, `bug`, `followup`.
A slice is identified by its sub-issue relation to its change, not by a kind; its
`type:slice` label is written only under the label opt-in and read as a legacy
fallback. Each provider answers two questions through an optional
capability on `WorkProvider`:

1. Which work-item types does this container (repository, project) offer, by name?
2. Set or read an item's type.

A provider without the capability keeps today's label behaviour unchanged.

| Tracker | Types | Where they are defined | Discover | Fallback when no fitting type |
|---|---|---|---|---|
| GitHub | Issue types, e.g. Task, Bug, Feature, Epic; one per issue; issues only, not PRs | Owner (organization or personal account; sets differ, e.g. Task/Bug/Feature without Epic) | GraphQL `repository.issueTypes` | Repository label `type:epic`, under the label opt-in |
| GitLab | Work item types: Issue, Task, Incident, Epic (paid tiers), custom types on newer versions | Instance/top-level group | GraphQL work item types for the namespace; create with `workItemTypeId` | Scoped label `type::epic` (scoped labels are mutually exclusive, the closest label equivalent to a type) |
| Jira | Issue (work) types are **mandatory**: Epic, Story, Task, Bug, Sub-task by default; per-project schemes | Project (issue type scheme) | `GET /rest/api/{2,3}/issue/createmeta/{project}/issuetypes` | None needed for the kind; a type must always be chosen, so the mapping falls back to the project's default type |
| Beads | `issue_type` field (already used for epics) | Local | n/a | n/a |

So the mapping is: kind → *one* type name → set it if the container offers it
→ else the provider's fallback (label under the opt-in, or the project's default
type where a type is mandatory). Defaults: epic → `Epic`; bug → `Bug`; task, followup →
`Task`. Teams override per repository or project in specsync config (e.g. epic →
`Feature`, or bug → `Defect`, or Jira task → `Story`), so their way of working is
configured, not patched in.

## Scope of this change

GitHub implements the capability now, and Beads keeps its existing `issue_type`.
The interface and config are shaped so a GitLab or Jira provider only has to
answer "which types" and "set/read type". Neither provider is built here.

## Boundary with `epic-sub-issues`

`epic-sub-issues` owns where a child's candidate parent comes from (native
`parent`, then the legacy Related scan) and attaching children as sub-issues.
This change owns the predicate that decides whether a candidate *is* an epic
(type, then legacy label, then body marker); `epic-sub-issues` calls it. The
`type:slice` label lookup stays as a legacy read fallback; slices are already
native sub-issues (`SliceProjector.LinkSubIssue`), and `epic-sub-issues` reuses
that capability for epics.

## Detection and caching

One type lookup per container per run, cached beside the label cache. A failed
or empty lookup means "no types" for that run; specsync prints a single notice
and continues (with kind labels only if `-labels` is on).

## References

- GitHub: planning and tracking work for your team or project (issue types and labels).
- Discussions on adopting types next to existing type labels (python.org, Mozilla bug-management label guidance).
- GitLab: work items and configurable work item types; migrating epic APIs to work items.
- Jira: work types and hierarchy; createmeta per-project issue type discovery.
