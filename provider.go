package specsync

import (
	"context"
	"time"
)

// findRetryDelays bounds the total added latency of findWithRetry: two
// short retries, ~1.2s worst case. It only costs anything when Find
// genuinely returns "not found" — a cache hit skips Find entirely, and a
// real hit returns on the first attempt.
var findRetryDelays = []time.Duration{400 * time.Millisecond, 800 * time.Millisecond}

// findWithRetry calls find, retrying after each delay in findRetryDelays
// when it reports "not found" (nil, nil) — a short backoff against tracker
// search-index propagation lag right after a different process (or a
// different CI run, since the local ref cache is never committed) just
// created the same item moments ago. Returns immediately on a real hit or a
// real error; only a genuine "not found" pays the retry cost, and even then
// only up to the bound above.
func findWithRetry(ctx context.Context, find func(ctx context.Context) (*Ref, error)) (*Ref, error) {
	for i := 0; ; i++ {
		ref, err := find(ctx)
		if err != nil || ref != nil {
			return ref, err
		}
		if i >= len(findRetryDelays) {
			return nil, nil
		}
		select {
		case <-time.After(findRetryDelays[i]):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// WorkItem is the provider-agnostic projection of a Change. Providers render it
// into their own issue/card shape.
type WorkItem struct {
	Slug         string
	Title        string
	Body         string // proposal plus rendered tasks; the provider prepends identity
	Stage        Stage
	Priority     int
	Closed       bool // desired state when ManageClosed is true
	ManageClosed bool // provider must enforce the desired open/closed state

	// CloseReason, DuplicateOf and CloseComment shape the close when one
	// happens. Providers without close reasons ignore them.
	CloseReason  string
	DuplicateOf  string
	CloseComment string

	Labels []string // explicit labels (when non-nil, overrides Stage/Priority)

	// KeepLabels leaves an existing issue's labels exactly as they are: Labels
	// apply only when the push creates the issue. Epics and slices set it, as
	// does the Related edit on an epic's child.
	KeepLabels bool

	// Kind is the specsync kind of a new item (KindEpic, KindBug, ...), or ""
	// for none. A provider with the KindTyper capability sets the matching
	// type when the push creates the item; an existing item is never changed.
	Kind string

	// Force overrides a provider's stale-ref guards (e.g. GitHubProvider's
	// refusal to write to a closed issue). Off by default: those guards exist
	// specifically to stop a write that would otherwise silently "succeed"
	// against the wrong issue.
	Force bool

	// ManagedLabels controls whether desiredLabels adds the decorative
	// "specsync" and "stage:<stage>" labels. Off by default: neither is read
	// back by specsync itself (issue identity is the body marker; stage for
	// board users comes from the Projects Status field), so unconditionally
	// adding them is pure noise in a repo where every issue is already
	// specsync's. Set via Options.Labels / the -labels flag for repos that
	// want native-label triage. Without it a push to an existing issue adds
	// and removes neither. priority:<n> is unaffected either way.
	ManagedLabels bool

	// DesignNotes is design.md's raw content, already folded into Body's
	// "## Design notes" section. Carried separately so a provider with a body
	// size limit (GitHub) can move it to a linked comment instead.
	DesignNotes string
}

// IsComplete reports whether the work item is fully done: either archived
// or every task checked. This is used to detect human moves to Done when
// the change is not yet complete.
func (w WorkItem) IsComplete() bool {
	return w.Stage == StageArchived || w.Stage == StageComplete
}

// Ref is the disposable binding between a Change and its projection in one
// provider. It is cached locally (never committed) and is always rebuildable
// from the identity marker the provider writes into the item body.
type Ref struct {
	Provider string `json:"provider"`
	ID       string `json:"id"`                 // provider-internal id / number
	URL      string `json:"url"`                // human-facing link
	BaseSHA  string `json:"base_sha,omitempty"` // SHA-256 of tasks.md at last sync (for 3-way reconcile)
	Base     string `json:"base,omitempty"`     // base tasks.md content at last sync (for 3-way reconcile)

	// BaseClosed is the open/closed state specsync itself last asserted on the
	// item — the merge base for open/closed, exactly as Base is for tasks.md. nil
	// means specsync has never asserted it (first sync, or a discarded cache), and
	// is deliberately distinct from false: it is the difference between "specsync
	// left this open" and "specsync has no claim here". Only a base of true
	// licenses a reopen; see the reopen gate in the GitHub provider's Push.
	BaseClosed *bool `json:"base_closed,omitempty"`

	// ClosedDeferred carries a human-readable reason when specsync deferred to an
	// external close (e.g., "externally closed by merged PR", "never asserted").
	// It is not persisted to the ref cache — only a transient notification.
	ClosedDeferred string `json:"-"`

	// Adopted is set when Push found an existing item by its identity marker
	// instead of creating one, so a run with no cached ref still reports an
	// update as an update. Transient, like ClosedDeferred.
	Adopted bool `json:"-"`

	// ItemType and KindLabel report how a push classified the item it
	// created: the type it actually set, and the kind label it added (in place
	// of a missing or refused type). Transient, like Adopted.
	ItemType  string `json:"-"`
	KindLabel string `json:"-"`

	// RemoteClosed is the item's closed state as read by the lookup that found
	// it (the marker search). false also means "not read", so it may only make
	// a guard stricter, never looser. Transient, like Adopted.
	RemoteClosed bool `json:"-"`
}

// WorkProvider projects WorkItems outward. Implementations must be idempotent:
// Push with an existing ref updates the projection; without one it creates (and
// should defend against duplicates via Find).
type WorkProvider interface {
	// Name identifies the provider, e.g. "github". Used as the ref-cache key.
	Name() string

	// Push creates or updates the projection and returns its ref.
	Push(ctx context.Context, item WorkItem, existing *Ref) (Ref, error)

	// Find locates an existing projection by slug (via the identity marker),
	// returning (nil, nil) when none exists. Used to rebuild a lost cache.
	Find(ctx context.Context, slug string) (*Ref, error)
}

// FetchedItem is an existing provider item read back so it can be projected into
// a local OpenSpec change. It is the inbound counterpart of WorkItem.
type FetchedItem struct {
	ID     string
	URL    string
	Title  string
	Body   string
	Closed bool
	Labels []string
	Type   string // the issue type, e.g. Bug; "" when none or the tracker has no types
}

// IssueReader is an optional provider capability: reading an existing item by
// its provider id. Providers that support the issue-first pull flow implement
// it; the core detects it via type assertion so the minimal WorkProvider
// contract stays small.
type IssueReader interface {
	// Get fetches an existing item by its provider id (e.g. issue number).
	Get(ctx context.Context, id string) (FetchedItem, error)
}

// IssueMarkerWriter is an optional, type-asserted provider capability: persist
// the identity marker into an existing item's body. `pull` uses it so a change
// linked to an existing issue stays rediscoverable via Find even if the local
// ref cache is lost. Providers that always embed the marker on write (or model
// identity differently) simply don't implement it.
type IssueMarkerWriter interface {
	// EnsureMarker upserts the identity marker for slug into item id's body,
	// given its current body. It reports whether a write occurred and is
	// idempotent: a body already carrying the marker triggers no write.
	EnsureMarker(ctx context.Context, id, slug, body string) (bool, error)
}

// DesignNotesCommentReader is an optional, type-asserted provider capability:
// reading back a design-notes overflow comment's content by issue id, so
// `pull` can reconstitute design.md when the issue body carries only a
// linked stub. found is false when no such comment exists or it's marked
// stale; providers without comment overflow simply don't implement it.
type DesignNotesCommentReader interface {
	ReadDesignNotesComment(ctx context.Context, issueID, slug string) (content string, found bool, err error)
}

// TaskStateReader is an optional, type-asserted provider capability: report the
// external done-state of a change's tasks, keyed by normalized task text. It
// exists because not every provider models tasks as checkboxes inside one item
// body. The GitHub provider does (one issue, a "## Tasks" checklist), so it
// needs no TaskStateReader — reconcile reads its body via IssueReader and parses
// the checkboxes. Beads instead models one bead per task, so done-state lives in
// per-bead open/closed status; it implements TaskStateReader to surface that.
//
// reconcile prefers a TaskStateReader when present and otherwise falls back to
// the IssueReader+body-parse path, then feeds the resulting map through the same
// merge. existing is the resolved ref (may be nil); a nil/empty result means
// "no external state yet" and reconcile becomes a no-op.
type TaskStateReader interface {
	TaskStates(ctx context.Context, slug string, existing *Ref) (map[string]bool, error)
}

// CommitSource yields the commits reachable in a revision range, parsed as
// Conventional Commits. It is an optional, type-asserted capability (like
// IssueReader): the Git implementation shells out to `git log`. An empty since
// defaults to the most recent reachable tag; an empty until defaults to HEAD.
// When paths is non-empty, only commits touching those path globs are returned
// (the area-scope path filter).
type CommitSource interface {
	Commits(ctx context.Context, since, until string, paths []string) ([]Commit, error)
}

// OpenSpecDelta is one requirement delta of an OpenSpec change, as reported by
// `openspec show --json --deltas-only`. Operation is ADDED, MODIFIED, or REMOVED.
type OpenSpecDelta struct {
	Spec        string
	Operation   string
	Requirement string
}

// OpenSpecChange is the metadata specsync reads from the openspec CLI for a
// change. Status is OpenSpec's task-derived status (e.g. in-progress, complete),
// distinct from specsync's own .status convention.
type OpenSpecChange struct {
	Name           string
	Status         string
	CompletedTasks int
	TotalTasks     int
	Deltas         []OpenSpecDelta
}

// TraceabilityProvider is an optional, type-asserted provider capability:
// generating the reference line that goes into a PR body to link back to the
// change's tracker issue. The line is "Part of #N" by default and upgrades to
// "Closes #N" only when every task in the change is complete (the same
// predicate -close-completed uses). Multi-provider implementations differ in
// syntax (GitLab uses "Related to #N" instead of "Part of #N"); the core
// detects the interface via type assertion so the minimal WorkProvider contract
// stays small.
type TraceabilityProvider interface {
	// ReferenceLine returns the PR-body reference line for ref, using the
	// provider's syntax (e.g. "Part of #42" for GitHub, "Related to #42" for
	// GitLab). When allTasksComplete is true the line upgrades to a closing
	// keyword ("Closes #42"); otherwise it stays non-closing ("Part of #42").
	ReferenceLine(ref Ref, allTasksComplete bool) string
}

// BoardTarget names an opt-in GitHub ProjectV2 board to project a synced change
// onto, plus the knobs for that projection. A zero BoardTarget (empty Owner)
// means "no board" and MUST result in no board operations at all.
type BoardTarget struct {
	Owner  string // org or user login that owns the project
	Number int    // project number, e.g. 6 in owner/6

	// Assignee is the login to assign; "" or "me"/"@me" means the acting viewer.
	Assignee string

	// StatusMapping overrides the default stage->Status-name mapping per stage.
	// A stage present here is treated as an explicit configuration, so an unknown
	// name fails loud (no positional fallback). Absent stages use the defaults
	// (active/complete -> "In progress", archived -> "Done") with a positional
	// fallback to the board's first non-terminal / terminal option.
	StatusMapping map[Stage]string
}

// Configured reports whether a board target is set. Unset = no board behavior.
func (t BoardTarget) Configured() bool { return t.Owner != "" }

// BoardPlan describes what a board projection did (real run) or would do
// (dry-run). It is the render surface for -dry-run and the human-facing summary.
type BoardPlan struct {
	ProjectID      string
	AlreadyOnBoard bool
	AddedToBoard   bool // an item was (or would be) added via addProjectV2ItemById

	StatusField    string // the resolved Status field name ("Status")
	StatusName     string // the status name specsync set (or would set); "" = left alone
	StatusOptionID string // the option ID for the status (for three-way merge)
	CurrentStatus  string // the board Status before specsync acted
	StatusSkipped  string // reason the Status was left unchanged (human curation), if any

	HumanMovedToDone   string // reason: human moved to Done with incomplete tasks (specsync won't drag back)
	HumanMovedToActive string // reason: human moved to active on a complete change (reopen signal)

	AssigneeLogin string // the login specsync assigned (or would assign); "" = none
	AssignSkipped string // reason the assignee was left unchanged, if any
}

// BoardProjector is an optional, type-asserted provider capability: projecting a
// synced change's issue onto a GitHub ProjectV2 board — detecting membership,
// ensuring the issue is on the board, mapping its stage to the board Status
// field, and assigning it, all idempotently and without clobbering human
// curation. Providers that have no board concept simply don't implement it, and
// sync/pull skip board work entirely. When target is unconfigured this MUST be a
// no-op that issues no board calls.
// LabelApplier can add and remove labels on an existing issue.
type LabelApplier interface {
	ApplyLabelDelta(ctx context.Context, issueNum string, add, remove []string) error
}

type BoardProjector interface {
	// ProjectOntoBoard reconciles ref's issue with target. When dryRun is set it
	// performs only read queries and returns the plan it would apply, making no
	// mutation. item.Stage drives the Status mapping. changeDir is the local
	// change directory for board-state persistence (two-way merge).
	ProjectOntoBoard(ctx context.Context, target BoardTarget, ref Ref, item WorkItem, dryRun bool, changeDir string) (BoardPlan, error)
}

// IssueSearcher is an optional, type-asserted provider capability: finding open
// issues by a free-text query. `scan` uses it to surface in-area issues that
// link to no change. Providers that cannot search simply don't implement it, and
// scan degrades to omitting the issues section.
type IssueSearcher interface {
	SearchOpenIssues(ctx context.Context, query string) ([]FetchedItem, error)
}

// OpenSpecSource reads OpenSpec change metadata, completion status, and
// requirement deltas via the `openspec` CLI's JSON output. specsync defers to
// OpenSpec for the spec model rather than re-parsing markdown; this is the
// optional, type-asserted capability that provides it.
type OpenSpecSource interface {
	// Changes lists known changes with status (no deltas — cheap, called once).
	Changes(ctx context.Context) ([]OpenSpecChange, error)
	// Deltas returns the requirement deltas for one change (called per in-scope change).
	Deltas(ctx context.Context, change string) ([]OpenSpecDelta, error)
	// HasBaseline reports whether any accepted spec exists yet; when false, all
	// deltas are necessarily ADDED.
	HasBaseline(ctx context.Context) (bool, error)
}

// Close reasons accepted by archive.
const (
	CloseReasonCompleted  = "completed"
	CloseReasonNotPlanned = "not-planned"
	CloseReasonDuplicate  = "duplicate"
)

// CloseReasoner marks a provider that can close an issue with a reason.
type CloseReasoner interface {
	SupportsCloseReason() bool
}

// PriorArtLister is an optional provider capability: list the open items in
// the target, so a sync that is about to create one can point at what it might
// duplicate. Advisory only; a failure here is never worth failing a sync over.
type PriorArtLister interface {
	OpenIssues(ctx context.Context) ([]OpenIssue, error)
}
