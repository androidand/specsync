package specsync

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Topology is the read-only join across coordinated stores: for every change,
// its stage, owning store and repo, tracker issue, git branch, worktree path,
// epic parent, and linked sibling changes. Every field beyond
// Slug/Title/Stage is independently optional — a source that's unavailable
// narrows a row instead of dropping it or failing the whole command. See
// openspec/changes/agent-topology-command.
type Topology struct {
	Changes []ChangeTopology `json:"changes"`
	Status  []string         `json:"status,omitempty"`
	// RequestState says whether request lookups happened: "ok", "omitted"
	// (a provider failed) or "off" (-state=off). Empty when none was needed.
	// An absent pr block only means "no request" when this is "ok".
	RequestState string `json:"requestState,omitempty"`

	// requests are the request listings this run read, by lower-case repo;
	// a repo whose listing failed maps to nil.
	requests map[string]*ChangeRequestSet
}

// ChangeTopology is one row of the join.
type ChangeTopology struct {
	Slug     string         `json:"slug"`
	Title    string         `json:"title"`
	Stage    string         `json:"stage"`
	Store    string         `json:"store,omitempty"`
	Repo     string         `json:"repo,omitempty"`
	Issue    *TopologyIssue `json:"issue,omitempty"`
	Branch   string         `json:"branch,omitempty"`
	Worktree string         `json:"worktree,omitempty"`
	Epic     string         `json:"epic,omitempty"`
	Linked   []string       `json:"linked,omitempty"`
	// BlockedBy and Blocks are issue keys (owner/repo#N) from the change's
	// links.md; the relations graph also reads Blocks as the inverse.
	BlockedBy []string `json:"blockedBy,omitempty"`
	Blocks    []string `json:"blocks,omitempty"`
	// LinkedRefs are related issues (owner/repo#N) that are not changes in this
	// store and not the epic; the graph resolves them across clones.
	LinkedRefs []string `json:"linkedRefs,omitempty"`
	// Local and Attention come from git alone, for the row's worktree.
	Local     *LocalState `json:"local,omitempty"`
	Attention []string    `json:"attention,omitempty"`
	// Sync is advice for bringing the branch up to date. It is never executed.
	Sync *SyncAdvice `json:"sync,omitempty"`
	// NoChange marks the row for a branch that belongs to no change (Slug is empty).
	NoChange bool `json:"noChange,omitempty"`
	// TrackerOnly marks an epic's child whose repository has no local clone:
	// everything on the row comes from the tracker.
	TrackerOnly bool `json:"trackerOnly,omitempty"`
	// Tasks counts the change's checklist items.
	Tasks *TaskCount `json:"tasks,omitempty"`
	// Slice is the slice a `slice start` bound this row's branch to.
	Slice *SliceRef `json:"slice,omitempty"`
	// dir is the change folder, used to read its slice declarations.
	dir string
	// PR is the change request on the row's branch, from the work provider.
	PR *ChangeRequest `json:"pr,omitempty"`
	// RequestsUnknown is true when the row's branch or issue could have a request
	// but the lookup was skipped (-state=off) or failed, so a missing PR block
	// means "unknown", not "none". A provider that cannot list requests, or a
	// repository with no remote, leaves it false.
	RequestsUnknown bool `json:"requestsUnknown,omitempty"`
	// LastNote is the last line of the change's discoveries.md.
	LastNote string `json:"lastNote,omitempty"`
	// Sessions are the provider's sessions whose cwd is inside Worktree, most
	// recent first. Resume is how to pick the work up again.
	Sessions []SessionEntry `json:"sessions,omitempty"`
	Resume   string         `json:"resume,omitempty"`
}

// SliceRef names a slice of a change.
type SliceRef struct {
	N     int    `json:"n"`
	Title string `json:"title"`
}

// sliceForBranch returns the slice whose recorded binding names branch. Only a
// recorded binding counts; a branch name is never read for a slice number.
func sliceForBranch(changeDir, branch string) *Slice {
	if changeDir == "" || branch == "" {
		return nil
	}
	bindings, err := LoadSliceBindings(changeDir)
	if err != nil || len(bindings) == 0 {
		return nil
	}
	md, err := os.ReadFile(filepath.Join(changeDir, "tasks.md"))
	if err != nil {
		return nil
	}
	plan := ParseSlices(string(md))
	for n, b := range bindings {
		if b.Branch == branch {
			if s, ok := plan.Get(n); ok {
				return &s
			}
		}
	}
	return nil
}

// TaskCount is how many checklist items are done of the total.
type TaskCount struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// TopologyIssue is the tracker reference for one change. State is set only
// when a live tracker query (gh) succeeded; its absence is not an error.
type TopologyIssue struct {
	Provider string `json:"provider"`
	ID       string `json:"id"`
	URL      string `json:"url"`
	State    string `json:"state,omitempty"`
}

// TopologyOptions configures BuildTopology. OpenSpecDir/Slug/All are the
// public inputs; the rest are dependency seams overridable in tests (nil
// means "use the real implementation" — openspec/git/gh via exec.Command).
type TopologyOptions struct {
	OpenSpecDir string // the root store's openspec dir
	Slug        string // scope to one change; "" = every change
	All         bool   // include archived changes

	readCoordination func(ctx context.Context) (*Coordination, error)
	loadChanges      func(openspecDir string) ([]Change, error)
	loadRefs         func(changeDir string) (map[string]Ref, error)
	gitWorktreeList  func(ctx context.Context, repoDir string) (string, error)
	gitRemoteOrigin  func(ctx context.Context, repoDir string) (string, error)
	run              func(ctx context.Context, args ...string) (string, error) // gh
	localState       func(ctx context.Context, worktree string, lo LocalStateOptions) (*LocalState, error)

	// Dir, when set and Slug is empty, scopes the result to the worktree that
	// contains it: the current work. A branch that belongs to no change gets a
	// row with NoChange set. Outside a git worktree everything is returned.
	Dir        string
	gitCurrent func(ctx context.Context, dir string) (toplevel, branch string, err error)

	// Kinds maps the epic kind to its issue type and label (zero = defaults).
	Kinds KindConfig

	// LocalOnly (-state=off) skips every gh call and the provider: local git
	// facts only, instant and offline.
	LocalOnly bool

	// Cache, when set, serves a repo's request listing for a short time.
	// RefreshRequests skips reading it (the fresh listing is still stored).
	Cache           RequestCache
	RefreshRequests bool

	// changeRequests lists one repo's requests. nil set means the provider
	// cannot list them, which is silent. The default asks the GitHub provider.
	changeRequests func(ctx context.Context, repo string) (*ChangeRequestSet, error)

	// nativeBlockedBy reads the tracker's own blocked-by edges for issues, so
	// an edge set with `link -blocked-by` shows without links.md. nil set means
	// none are read. The default asks the GitHub provider.
	nativeBlockedBy func(ctx context.Context, issues []Ref) map[string][]string

	// Sync is the `sync:` config for suggestions; zero means the defaults.
	Sync SyncConfig

	// Budget is the -budget flag value and Exclude the -exclude globs for the
	// advisory size flags; the slice budget line, SPECSYNC_BUDGET and the
	// defaults fill in what they leave unset.
	Budget  string
	Exclude []string

	// NoConflictCheck skips the merge prediction, which writes git objects.
	NoConflictCheck bool

	// NoCoordination skips the coordinated sibling stores: the caller walks
	// the workspace itself and asks one store at a time.
	NoCoordination bool
	// IncludeUnlinked adds rows for worktrees and open requests that belong to
	// no change, and tolerates a store that has no openspec/ directory.
	IncludeUnlinked bool
}

// storeEntry is one coordinated store to scan: its repo root (for git
// commands) and its openspec directory (for LoadChanges).
type storeEntry struct {
	path        string
	openspecDir string
}

// BuildTopology joins every change across the root store and any coordinated
// sibling stores with its tracker issue, git branch, and worktree. It never
// returns an error for a degraded source — those narrow individual rows and
// are recorded in Topology.Status instead. The CLI decides what a fully
// empty result means (see cmd/specsync topology.go).
func BuildTopology(ctx context.Context, opts TopologyOptions) (*Topology, error) {
	if _, err := ResolveBudget(opts.Budget, "", os.Getenv(BudgetEnv)); err != nil {
		return nil, fmt.Errorf("size budget: %w", err)
	}
	if opts.readCoordination == nil {
		opts.readCoordination = ReadCoordination
	}
	if opts.loadChanges == nil {
		opts.loadChanges = LoadChanges
	}
	if opts.loadRefs == nil {
		opts.loadRefs = LoadRefs
	}
	if opts.gitWorktreeList == nil {
		opts.gitWorktreeList = gitWorktreeListReal
	}
	if opts.gitRemoteOrigin == nil {
		opts.gitRemoteOrigin = gitRemoteOriginReal
	}
	if opts.run == nil {
		opts.run = runGH
	}
	if opts.changeRequests == nil {
		run := opts.run
		opts.changeRequests = func(ctx context.Context, repo string) (*ChangeRequestSet, error) {
			var src ChangeRequestSource = NewGitHubProviderFuncWithRepo(repo, run)
			set, err := src.ChangeRequests(ctx)
			if err != nil {
				return nil, err
			}
			return &set, nil
		}
	}
	if opts.nativeBlockedBy == nil && !opts.LocalOnly {
		run := opts.run
		opts.nativeBlockedBy = func(ctx context.Context, issues []Ref) map[string][]string {
			return NativeBlockedBy(ctx, func(repo string) IssueDeps {
				return NewGitHubProviderFuncWithRepo(repo, run)
			}, issues)
		}
	}
	if opts.localState == nil {
		opts.localState = CollectLocalState
	}
	if opts.gitCurrent == nil {
		opts.gitCurrent = gitCurrentReal
	}

	var status []string
	addStatus := func(format string, args ...any) {
		status = append(status, fmt.Sprintf(format, args...))
	}

	repoRoot := filepath.Dir(opts.OpenSpecDir)
	if opts.Sync == (SyncConfig{}) {
		ways, _ := LoadWays(repoRoot)
		opts.Sync = ways.Sync
	}
	stores := []storeEntry{{path: repoRoot, openspecDir: opts.OpenSpecDir}}

	var coord *Coordination
	var cerr error
	if !opts.NoCoordination {
		coord, cerr = opts.readCoordination(ctx)
	}
	if cerr != nil {
		addStatus("openspec context unavailable: %v", cerr)
	} else if coord != nil {
		for _, m := range coord.Members {
			stores = append(stores, storeEntry{path: m.Path, openspecDir: filepath.Join(m.Path, "openspec")})
		}
	}

	type loadedChange struct {
		change Change
		store  storeEntry
		refs   map[string]Ref
	}

	var all []loadedChange
	urlToSlug := map[string]string{}
	for _, st := range stores {
		if opts.IncludeUnlinked {
			if info, err := os.Stat(st.openspecDir); err != nil || !info.IsDir() {
				continue
			}
		}
		changes, err := opts.loadChanges(st.openspecDir)
		if err != nil {
			addStatus("could not load changes from %s: %v", st.openspecDir, err)
			continue
		}
		for _, c := range changes {
			if !opts.All && c.Archived {
				continue
			}
			refs, rerr := opts.loadRefs(c.Dir)
			if rerr != nil {
				addStatus("could not read ref cache for %s: %v", c.Slug, rerr)
				refs = map[string]Ref{}
			}
			if len(refs) > 0 {
				_, ref := firstRef(refs)
				if ref.URL != "" {
					urlToSlug[ref.URL] = c.Slug
				}
			}
			all = append(all, loadedChange{change: c, store: st, refs: refs})
		}
	}

	worktrees := map[string][]worktreeEntry{}
	worktreeFailed := map[string]bool{}
	repos := map[string]string{}
	repoFailed := map[string]bool{}
	epicLabel := map[string]bool{}
	epics := &epicReader{run: opts.run, kinds: opts.Kinds}
	ghDown := opts.LocalOnly
	requestSets := map[string]*ChangeRequestSet{}
	requestState := ""
	if opts.LocalOnly {
		requestState = "off"
	}
	requestsFailed := map[string]bool{}

	worktreesOf := func(storePath string) []worktreeEntry {
		if entries, have := worktrees[storePath]; have {
			return entries
		}
		if worktreeFailed[storePath] {
			return nil
		}
		es, err := listWorktrees(ctx, opts.gitWorktreeList, storePath)
		if err != nil {
			worktreeFailed[storePath] = true
			addStatus("git worktree list failed in %s: %v", storePath, err)
			return nil
		}
		links := BranchChangeLinks(ctx, storePath)
		for i := range es {
			es[i].change = links[es[i].branch]
		}
		worktrees[storePath] = es
		return es
	}

	repoOf := func(storePath string) string {
		if repo, ok := repos[storePath]; ok {
			return repo
		}
		if repoFailed[storePath] {
			return ""
		}
		repo, err := opts.gitRemoteOrigin(ctx, storePath)
		if err != nil || repo == "" {
			repoFailed[storePath] = true
			addStatus("no git remote in store %s", storePath)
			return ""
		}
		repos[storePath] = repo
		return repo
	}

	// resolveWorktree finds a change's worktree: by slug, then by the issue
	// number in the branch name (feat/<issue>-<name>).
	resolveWorktree := func(storePath, slug, issueID string) (branch, path string, ok bool) {
		entries := worktreesOf(storePath)
		if entries == nil {
			return "", "", false
		}
		if b, p, m := matchWorktree(entries, slug); m {
			return b, p, true
		}
		return matchWorktreeByIssue(entries, issueID)
	}

	// requestsFor returns a repo's request listing, once per run. nil means it
	// is unavailable, which narrows rows and never fails the run.
	requestsFor := func(repo string) *ChangeRequestSet {
		if opts.LocalOnly || repo == "" || requestsFailed[repo] {
			return nil
		}
		if set, seen := requestSets[repo]; seen {
			return set
		}
		var got *ChangeRequestSet
		var err error
		if opts.Cache != nil && !opts.RefreshRequests {
			if cached, ok := opts.Cache.Get(repo); ok {
				got = &cached
			}
		}
		if got == nil {
			got, err = opts.changeRequests(ctx, repo)
			if err == nil && got != nil && opts.Cache != nil {
				opts.Cache.Put(repo, *got)
			}
		}
		if err != nil {
			requestsFailed[repo] = true
			requestState = "omitted"
			addStatus("request state omitted for %s: %s", repo, errReason(err))
			return nil
		}
		if requestState == "" {
			requestState = "ok"
		}
		if got != nil && got.Repo == "" {
			got.Repo = repo
		}
		requestSets[repo] = got
		if got != nil && got.Truncated {
			addStatus("request listing for %s may be truncated; older requests can be missing", repo)
		}
		return got
	}
	// requestsUnknown reports whether a repo's requests were not looked up
	// (-state=off) or the lookup failed, so a missing request means nothing. A
	// provider that cannot list requests, or a repo with no remote, is not
	// unknown: there is no request to know of. Call it after requestsFor.
	requestsUnknown := func(repo string) bool {
		return opts.LocalOnly || requestsFailed[repo]
	}

	// enrich adds everything that needs the row's branch and worktree: the
	// request, local git state, attention flags and the sync suggestion.
	warnedBudget := false
	enrich := func(row *ChangeTopology) {
		var cr *ChangeRequest
		if row.Branch != "" {
			if set := requestsFor(row.Repo); set != nil {
				cr = set.ForBranch(row.Branch)
				row.PR = cr
			} else {
				row.RequestsUnknown = requestsUnknown(row.Repo)
			}
		}

		// An open request's base is the branch this work is measured against.
		base := ""
		if cr != nil && cr.State == "open" && cr.Base != "" {
			base = "origin/" + cr.Base
		}
		sliceLine := BudgetLineForBranch(row.dir, row.Branch)
		if s := sliceForBranch(row.dir, row.Branch); s != nil {
			row.Slice = &SliceRef{N: s.N, Title: s.Title}
		}
		var ls *LocalState
		if row.Worktree != "" {
			budget, err := ResolveBudget(opts.Budget, sliceLine, os.Getenv(BudgetEnv))
			if err != nil {
				if !warnedBudget {
					warnedBudget = true
					addStatus("budget line of change %s ignored: %v", row.Slug, err)
				}
				budget, _ = ResolveBudget(opts.Budget, "", os.Getenv(BudgetEnv))
			}
			if got, err := opts.localState(ctx, row.Worktree, LocalStateOptions{Base: base, Budget: budget, Exclude: opts.Exclude, NoConflictCheck: opts.NoConflictCheck}); err != nil {
				addStatus("local state unavailable for %s: %v", rowLabel(*row), err)
			} else {
				ls = got
				row.Local = ls
				ls.NoSlicePlan = row.dir != "" && !HasSlices(row.dir)
			}
		}

		row.Attention = RowAttention(ls, cr)
		if ls != nil {
			row.Sync = SuggestSync(*ls, SyncInput{UnderReview: cr != nil && cr.State == "open" && !cr.Draft}, opts.Sync)
		}
	}

	// Scope to the current worktree: decided up front so other changes are
	// skipped before any per-change lookup.
	scoped, curTop, curBranch := false, "", ""
	if opts.Dir != "" && opts.Slug == "" {
		top, branch, err := opts.gitCurrent(ctx, opts.Dir)
		if err != nil {
			addStatus("not inside a git worktree (%s): showing every change", errReason(err))
		} else {
			scoped, curTop, curBranch = true, top, branch
		}
	}

	// isEpicRef asks the tracker once per issue whether it is an epic. An
	// issue that cannot be found or read (deleted, private) is no epic; any
	// other gh failure marks gh as down for the rest of the run.
	isEpicRef := func(ref Ref) (bool, error) {
		cacheKey := ref.Provider + "#" + ref.ID
		if isEpic, cached := epicLabel[cacheKey]; cached {
			return isEpic, nil
		}
		isEpic, err := epics.isEpic(ctx, repoFromKey(ref.Provider), ref.ID)
		if err != nil && issueUnreadable(err) {
			isEpic, err = false, nil
		}
		if err != nil {
			ghDown = true
			addStatus("gh unavailable: issue state omitted")
			return false, err
		}
		epicLabel[cacheKey] = isEpic
		return isEpic, nil
	}

	// parentOf returns the URL of an issue's native parent. The first ask for
	// a repository reads the parents of all its changes' issues in one query.
	// A server whose schema has no parent field (an older GitHub Enterprise)
	// has no native parents: that is not gh being down, and is not reported.
	parents := map[string]map[string]string{}
	noParents := false
	parentOf := func(repo, id string) string {
		if noParents || ghDown {
			return ""
		}
		key := strings.ToLower(repo)
		if got, ok := parents[key]; ok {
			return got[id]
		}
		var numbers []string
		for _, l := range all {
			if opts.Slug != "" && l.change.Slug != opts.Slug {
				continue
			}
			if k, ref := firstRef(l.refs); len(l.refs) > 0 && strings.EqualFold(repoFromKey(k), repo) && ref.ID != "" {
				numbers = append(numbers, ref.ID)
			}
		}
		got, err := NewGitHubProviderFuncWithRepo(repo, opts.run).parentsOf(ctx, repo, numbers)
		switch {
		case IsMissingField(err):
			noParents = true
		case err != nil:
			ghDown = true
			addStatus("gh unavailable: epic parents omitted (%s)", errReason(err))
		}
		parents[key] = got
		return got[id]
	}

	var rows []ChangeTopology
	for _, l := range all {
		c := l.change
		if opts.Slug != "" && c.Slug != opts.Slug {
			continue
		}
		if scoped {
			if _, path, ok := resolveWorktree(l.store.path, c.Slug, refIssueID(l.refs)); !ok || resolved(path) != resolved(curTop) {
				continue
			}
		}

		row := ChangeTopology{
			Slug:  c.Slug,
			Title: c.Title,
			Stage: string(c.Stage),
			Store: l.store.path,
			dir:   c.Dir,
		}
		row.LastNote = LastNote(c.Dir)
		if total, done := CountCheckboxes(c.TasksMarkdown); total > 0 {
			row.Tasks = &TaskCount{Done: done, Total: total}
		}

		row.Repo = repoOf(l.store.path)

		if len(l.refs) > 0 {
			key, ref := firstRef(l.refs)
			row.Issue = &TopologyIssue{Provider: key, ID: ref.ID, URL: ref.URL}
			issueRepo := repoFromKey(key)
			if !ghDown && ref.ID != "" && issueRepo != "" {
				state, err := fetchIssueState(ctx, opts.run, issueRepo, ref.ID)
				if err != nil {
					ghDown = true
					addStatus("gh unavailable: issue state omitted")
				} else {
					row.Issue.State = state
				}
			}
		}

		for _, r := range c.BlockedBy {
			row.BlockedBy = append(row.BlockedBy, refKey(r))
		}
		for _, r := range c.Blocks {
			row.Blocks = append(row.Blocks, refKey(r))
		}
		if opts.nativeBlockedBy != nil && !ghDown && len(l.refs) > 0 {
			_, own := firstRef(l.refs)
			for _, k := range opts.nativeBlockedBy(ctx, []Ref{own})[refKey(own)] {
				if !containsString(row.BlockedBy, k) {
					row.BlockedBy = append(row.BlockedBy, k)
				}
			}
		}

		if branch, path, matched := resolveWorktree(l.store.path, c.Slug, refIssueID(l.refs)); matched {
			row.Branch = branch
			row.Worktree = path
		} else if row.Issue != nil {
			if set := requestsFor(row.Repo); set != nil {
				if cr := set.ForIssue(repoFromKey(row.Issue.Provider), row.Issue.ID); cr != nil {
					row.Branch = cr.Branch
					for _, e := range worktreesOf(l.store.path) {
						if e.branch == cr.Branch {
							row.Worktree = e.path
							break
						}
					}
				}
			}
		}
		if row.Branch != "" {
			enrich(&row)
		} else if row.Issue != nil && requestsFor(row.Repo) == nil {
			row.RequestsUnknown = requestsUnknown(row.Repo) // a request could exist for the issue, but was not looked up
		}

		// A change's epic is its issue's native parent when that parent is an
		// epic, before any "## Related" link.
		if row.Issue != nil && repoFromKey(row.Issue.Provider) != "" {
			if parent := parentOf(repoFromKey(row.Issue.Provider), row.Issue.ID); parent != "" {
				if pref := refFromURL(parent); pref.ID != "" {
					if isEpic, err := isEpicRef(*pref); err == nil && isEpic {
						row.Epic = parent
					}
				}
			}
		}

		for _, link := range c.Links {
			if slug, known := urlToSlug[link.URL]; known {
				row.Linked = append(row.Linked, slug)
				continue
			}
			ref := refFromURL(link.URL)
			if row.Epic != "" || ghDown {
				if ref != nil && refKey(*ref) != "" && !sameIssueURL(link.URL, row.Epic) {
					row.LinkedRefs = append(row.LinkedRefs, refKey(*ref))
				}
				continue
			}
			// An unresolved related URL might be the change's coordination
			// epic (without sub-issues, specsync epic never writes a local
			// link back to the child, only a remote "## Related" edit — see
			// epic.go). Confirm via the epic's identity marker (or its legacy
			// "type:epic" label) rather than guessing from text, since a
			// sibling link renders identically.
			if ref == nil || ref.ID == "" || ref.Provider == "" {
				continue
			}
			isEpic, err := isEpicRef(*ref)
			if err != nil {
				continue
			}
			if isEpic {
				row.Epic = link.URL
			} else if k := refKey(*ref); k != "" {
				row.LinkedRefs = append(row.LinkedRefs, k)
			}
		}

		rows = append(rows, row)
	}

	if opts.IncludeUnlinked && !scoped {
		for _, st := range stores {
			rows = append(rows, unlinkedRows(st, rows, repoOf(st.path), worktreesOf(st.path), requestsFor, enrich)...)
		}
	}

	if scoped && len(rows) == 0 {
		row := ChangeTopology{NoChange: true, Branch: curBranch, Worktree: curTop}
		if repo, err := opts.gitRemoteOrigin(ctx, curTop); err == nil {
			row.Repo = repo
		}
		enrich(&row)
		rows = append(rows, row)
	}

	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if (a.Slug == "") != (b.Slug == "") {
			return b.Slug == ""
		}
		if a.Slug == "" {
			return a.Repo+"\x00"+a.Branch < b.Repo+"\x00"+b.Branch
		}
		return a.Slug < b.Slug
	})

	listed := map[string]*ChangeRequestSet{}
	for repo, set := range requestSets {
		if set == nil {
			set = &ChangeRequestSet{Repo: repo} // the provider cannot list requests: there are none to know of
		}
		listed[strings.ToLower(repo)] = set
	}
	for repo := range requestsFailed {
		listed[strings.ToLower(repo)] = nil
	}
	return &Topology{Changes: rows, Status: status, RequestState: requestState, requests: listed}, nil
}

// fetchIssueState returns an issue's open/closed state via gh.
func fetchIssueState(ctx context.Context, run func(context.Context, ...string) (string, error), repo, id string) (string, error) {
	out, err := run(ctx, "issue", "view", id, "-R", repo, "--json", "state", "-q", ".state")
	if err != nil {
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(out)), nil
}

// epicReader decides, via gh, whether issues are specsync epics: the body
// starts with the "specsync:change=epic:" identity marker, the issue has the
// epic kind label (type:epic, from before types or under the label opt-in), or
// its issue type is the one epic maps to.
type epicReader struct {
	run   func(context.Context, ...string) (string, error)
	kinds KindConfig
	// noTypeField is set once gh rejects the issueType field (an older gh, a
	// GitHub Enterprise without issue types); the run stops asking for it.
	noTypeField bool
}

// isEpic reads the issue once, with its type when types are on and gh knows
// the field; a rejected field is retried without it, once per run.
func (r *epicReader) isEpic(ctx context.Context, repo, id string) (bool, error) {
	fields := "labels,body"
	if r.kinds.TypeFor(KindEpic) != "" && !r.noTypeField {
		fields += ",issueType"
	}
	out, err := r.run(ctx, "issue", "view", id, "-R", repo, "--json", fields)
	if err != nil && fields != "labels,body" {
		if out, err = r.run(ctx, "issue", "view", id, "-R", repo, "--json", "labels,body"); err == nil {
			r.noTypeField = true
		}
	}
	if err != nil {
		return false, err
	}
	var v struct {
		Body   string `json:"body"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		IssueType *struct {
			Name string `json:"name"`
		} `json:"issueType"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return false, fmt.Errorf("parse gh issue view: %w", err)
	}
	labels := make([]string, 0, len(v.Labels))
	for _, l := range v.Labels {
		labels = append(labels, l.Name)
	}
	itemType := ""
	if v.IssueType != nil {
		itemType = v.IssueType.Name
	}
	return r.kinds.IsKind(KindEpic, itemType, labels, v.Body) || slices.Contains(labels, "type:epic"), nil
}

// epicMarkerPrefix is how every epic body starts: renderBody prepends the
// identity marker marker("epic:<slug>") as an HTML comment. Derived from
// marker() so the two cannot drift.
var epicMarkerPrefix = strings.TrimSuffix(marker("epic:"), " -->")

// hasEpicMarker reports whether body starts with an epic identity marker.
// Only the leading comment counts: an issue that mentions the marker text in
// prose or a code span is not an epic. specsync regenerates the whole epic
// body on every run, so the marker is always first.
func hasEpicMarker(body string) bool {
	return strings.HasPrefix(strings.TrimSpace(body), epicMarkerPrefix)
}

// worktreeEntry is one entry from `git worktree list --porcelain`.
type worktreeEntry struct {
	path   string
	branch string // short branch name (e.g. "feat/159-x"); "" when detached or bare
	change string // the change `specsync start` linked the branch to, if any
}

// BranchChangeLinks reads the branch-to-change links `specsync start` records
// (branch.<name>.specsyncChange), keyed by branch. A failed read is no links.
func BranchChangeLinks(ctx context.Context, repoDir string) map[string]string {
	out, err := gitIn(ctx, repoDir, "config", "--get-regexp", `^branch\..*\.specsyncchange$`)
	links := map[string]string{}
	if err != nil {
		return links
	}
	for _, line := range strings.Split(out, "\n") {
		key, slug, ok := strings.Cut(line, " ")
		if name, found := strings.CutSuffix(strings.TrimPrefix(key, "branch."), ".specsyncchange"); ok && found {
			links[name] = strings.TrimSpace(slug)
		}
	}
	return links
}

// gitWorktreeListReal shells out to `git -C repoDir worktree list --porcelain`.
func gitWorktreeListReal(ctx context.Context, repoDir string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", repoDir, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// gitRemoteOriginReal shells out to `git -C repoDir remote get-url origin`
// and parses it into "owner/name".
func gitRemoteOriginReal(ctx context.Context, repoDir string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", repoDir, "remote", "get-url", "origin").Output()
	if err != nil {
		return "", err
	}
	return parseGitRemoteURL(strings.TrimSpace(string(out))), nil
}

// listWorktrees parses `git worktree list --porcelain` output into entries.
// A bare repo or a worktree with a detached HEAD has no "branch" line and is
// returned with branch == "" — it simply can't match any change.
func listWorktrees(ctx context.Context, run func(context.Context, string) (string, error), repoDir string) ([]worktreeEntry, error) {
	out, err := run(ctx, repoDir)
	if err != nil {
		return nil, err
	}

	var entries []worktreeEntry
	var cur *worktreeEntry
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			if cur != nil {
				entries = append(entries, *cur)
			}
			cur = &worktreeEntry{path: strings.TrimPrefix(line, "worktree ")}
		case strings.HasPrefix(line, "branch "):
			if cur != nil {
				cur.branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
			}
		}
	}
	if cur != nil {
		entries = append(entries, *cur)
	}
	return entries, nil
}

// worktreeBranchPattern matches <type>/<issue>-<slug> for any of BranchPrefixes.
var worktreeBranchPattern = regexp.MustCompile(`^` + BranchPrefixPattern + `/\d+-(.+)$`)

// matchWorktree finds the worktree for a change: first by the link start
// recorded, then by branch name (<type>/<n>-<slug>), then by directory
// basename, per agent-topology-command.
func matchWorktree(entries []worktreeEntry, slug string) (branch, path string, ok bool) {
	for _, e := range entries {
		if e.change == slug {
			return e.branch, e.path, true
		}
	}
	for _, e := range entries {
		if m := worktreeBranchPattern.FindStringSubmatch(e.branch); m != nil && m[1] == slug {
			return e.branch, e.path, true
		}
	}
	for _, e := range entries {
		if filepath.Base(e.path) == slug {
			return e.branch, e.path, true
		}
	}
	return "", "", false
}

// errReason returns the last non-empty line of an error: for a failed gh call
// that is gh's own message, without the echoed command line.
func errReason(err error) string {
	lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// rowLabel names a row in messages: its slug, or its branch for a branch with no change.
func rowLabel(r ChangeTopology) string {
	if r.Slug != "" {
		return r.Slug
	}
	return r.Branch
}

// gitCurrentReal returns the top level of the worktree containing dir and its
// current branch ("" when HEAD is detached).
func gitCurrentReal(ctx context.Context, dir string) (string, string, error) {
	top, err := gitIn(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", err
	}
	branch, err := gitIn(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return top, "", nil // a repo with no commits yet has no branch name
	}
	if branch == "HEAD" {
		branch = ""
	}
	return top, branch, nil
}

// refIssueID returns the issue number from a change's first ref, or "".
func refIssueID(refs map[string]Ref) string {
	if len(refs) == 0 {
		return ""
	}
	_, ref := firstRef(refs)
	return ref.ID
}

// issueInBranch matches a leading issue number: feat/186-name or 186-name.
var issueInBranch = regexp.MustCompile(`^(?:[^/]+/)?(\d+)-`)

// matchWorktreeByIssue finds the worktree whose branch starts with the issue
// number, comparing whole numbers (18 does not match 186).
func matchWorktreeByIssue(entries []worktreeEntry, issueID string) (branch, path string, ok bool) {
	if issueID == "" {
		return "", "", false
	}
	for _, e := range entries {
		if m := issueInBranch.FindStringSubmatch(e.branch); m != nil && m[1] == issueID {
			return e.branch, e.path, true
		}
	}
	return "", "", false
}

// unlinkedRows returns rows for the store's worktrees and open requests that
// no change claims: work with a branch and no change. The main worktree on a
// branch with no open request is not work and is left out.
func unlinkedRows(st storeEntry, existing []ChangeTopology, repo string, entries []worktreeEntry,
	requestsFor func(string) *ChangeRequestSet, enrich func(*ChangeTopology)) []ChangeTopology {
	claimedPath, claimedBranch := map[string]bool{}, map[string]bool{}
	for _, r := range existing {
		if r.Store != st.path {
			continue
		}
		if r.Worktree != "" {
			claimedPath[resolved(r.Worktree)] = true
		}
		if r.Branch != "" {
			claimedBranch[r.Branch] = true
		}
	}
	set := requestsFor(repo)
	hasOpen := func(branch string) bool {
		if set == nil || branch == "" {
			return false
		}
		cr := set.ForBranch(branch)
		return cr != nil && cr.State == "open"
	}

	var out []ChangeTopology
	seen := map[string]bool{}
	for _, e := range entries {
		if e.branch == "" {
			continue
		}
		seen[e.branch] = true
		if claimedPath[resolved(e.path)] || (e.branch != "" && claimedBranch[e.branch]) {
			continue
		}
		if resolved(e.path) == resolved(st.path) && !hasOpen(e.branch) {
			continue
		}
		row := ChangeTopology{NoChange: true, Store: st.path, Repo: repo, Branch: e.branch, Worktree: e.path}
		enrich(&row)
		out = append(out, row)
	}
	if set != nil {
		for _, cr := range set.Requests {
			if cr.State != "open" || cr.Fork || seen[cr.Branch] || claimedBranch[cr.Branch] {
				continue
			}
			seen[cr.Branch] = true
			row := ChangeTopology{NoChange: true, Store: st.path, Repo: repo, Branch: cr.Branch}
			enrich(&row)
			out = append(out, row)
		}
	}
	return out
}

// refKey names an issue reference as owner/repo#N, or "" when the provider is
// not a repository.
func refKey(r Ref) string {
	repo := repoFromKey(r.Provider)
	if repo == "" || r.ID == "" {
		return ""
	}
	return repo + "#" + r.ID
}

// issueUnreadable reports whether a gh failure is about one issue (deleted,
// transferred away, or private to this token) rather than gh or the network.
func issueUnreadable(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "could not resolve to") || strings.Contains(msg, "not found") || strings.Contains(msg, "http 404")
}
