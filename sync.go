package specsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

// SpecSource is the interface for loading and saving spec changes from disk.
// Implementations include FileSpecSource (default, reads OpenSpec directory)
// and BeadsSource (placeholder). The spec package (pkg/spec) provides
// concrete implementations for external use.
//
// To add a new spec format, implement this interface. The core logic (Sync,
// Pull, Board, etc.) operates on []Change regardless of the source, so adding
// a new format requires only implementing SpecSource — no changes to core logic.
type SpecSource interface {
	// Name returns the spec source identifier (e.g., "openspec", "beads").
	Name() string

	// LoadChanges loads all changes from the spec directory.
	// Returns empty slice if no changes found (not an error).
	LoadChanges(specDir string) ([]Change, error)

	// SaveChange persists a change to disk (for future: metadata updates, etc.).
	SaveChange(change Change) error
}

// FileSpecSource is the default SpecSource implementation for the OpenSpec
// directory format. It delegates to LoadChanges/LoadChange from the root package.
type FileSpecSource struct{}

// Name returns "openspec".
func (s FileSpecSource) Name() string { return "openspec" }

// LoadChanges loads all changes from the OpenSpec directory.
func (s FileSpecSource) LoadChanges(specDir string) ([]Change, error) {
	return LoadChanges(specDir)
}

// SaveChange is a no-op; future implementations may write back to .specsync/metadata.json.
func (s FileSpecSource) SaveChange(_ Change) error { return nil }

// Ensure FileSpecSource implements SpecSource.
var _ SpecSource = FileSpecSource{}

// BeadsSource is a placeholder for Beads spec format support.
// It implements SpecSource but returns "not implemented" for all operations.
type BeadsSource struct{}

// Name returns "beads".
func (s BeadsSource) Name() string { return "beads" }

// LoadChanges returns an error indicating Beads support is not yet implemented.
func (s BeadsSource) LoadChanges(_ string) ([]Change, error) {
	return nil, fmt.Errorf("beads support not yet implemented")
}

// SaveChange returns an error indicating Beads support is not yet implemented.
func (s BeadsSource) SaveChange(_ Change) error {
	return fmt.Errorf("beads support not yet implemented")
}

// Ensure BeadsSource implements SpecSource.
var _ SpecSource = BeadsSource{}

// Options configures a sync run.
type Options struct {
	OpenSpecDir    string         // path to the spec root (openspec/, beads/, etc.)
	SpecSource     SpecSource     // spec loader; defaults to FileSpecSource when nil
	Provider       WorkProvider   // target tracker (deprecated: use Providers)
	Providers      []WorkProvider // set of providers to fan-out to; Provider is used when Providers is nil
	Slug           string         // if set, only this change is synced
	DryRun         bool           // when true, never persist refs to the cache
	Reconcile      bool           // when true, merge issue checkbox state into tasks.md before pushing
	CloseCompleted bool           // when true, a change whose every task is checked projects as closed
	Project        BoardTarget    // optional GitHub Projects board; unset = no board operations
	Linker         Linker         // optional linker to resolve issue refs; nil = cache-only
	// Force overrides provider stale-ref guards (e.g. refusing to write to a
	// closed issue). Off by default; see WorkItem.Force.
	Force bool
	// CloseReason, DuplicateOf and CloseComment apply when the change closes.
	// A reason other than completed closes the issue even when the change is
	// not complete.
	CloseReason  string
	DuplicateOf  string
	CloseComment string
	// Labels controls whether synced issues get the decorative "specsync"
	// and "stage:<stage>" labels. Off by default (neither is read back by
	// specsync itself); pass true (the -labels flag) to restore them for
	// repos that want native-label triage. priority:<n> is unaffected.
	Labels bool
	// Slices projects each declared slice of a change as a child issue of the
	// change's issue (blocked-by per `after`), or lists the slices in the issue
	// body when the provider cannot nest issues. Off by default.
	Slices bool
}

// Result reports what a sync run did.
type Result struct {
	Created int
	Updated int
	Items   []ItemResult
}

// ProviderResult records the outcome for one provider on one change.
type ProviderResult struct {
	ProviderName   string
	Slug           string
	URL            string
	Created        bool
	PriorArt       []PriorArtMatch // open issues that may already cover a created change
	Flips          []TaskFlip
	Error          error
	ClosedDeferred string // reason specsync left the item's closed state alone
	// Skipped says why nothing was written for this change, when that is not a
	// failure: an archived change whose duplicate issues are all closed.
	Skipped string
}

// ItemResult records the outcome for one change.
type ItemResult struct {
	Slug     string
	URL      string
	Created  bool
	PriorArt []PriorArtMatch // open issues that may already cover a created change
	Flips    []TaskFlip      // task states merged in from the issue (reconcile)
	// TitleSuggestion is a tighter variant of the change's title, set only
	// when shortenTitle would modify it. Sync always pushes the proposal H1
	// verbatim — the title is the author's content, not specsync's to edit —
	// but surfaces the suggestion so the author can shorten it at the source.
	TitleSuggestion string
	// Board reports the board projection; BoardConfigured is false when no target
	// project was configured (in which case Board is zero and no board calls ran).
	BoardConfigured bool
	Board           BoardPlan
	// Providers holds per-provider results when fan-out is used.
	Providers []ProviderResult
	// ClosedDeferred carries the deferral reason when no provider fan-out is used.
	ClosedDeferred string
	// Slices lists what projecting the change's slices did (or would do);
	// SliceFailures names each step that failed, to be retried by the next run.
	Slices        []string
	SliceFailures []string
	// Dependencies lists the GitHub dependency edges the sync added, removed
	// or found only on GitHub; DependencyFailures names each edge that could
	// not be projected, to be retried by the next run.
	Dependencies       []string
	DependencyFailures []string
}

// Sync projects every change into the provider(s), idempotently. When
// Providers is set, it fans out to each provider independently (star model:
// OpenSpec ↔ each provider, never provider ↔ provider). When Providers is
// nil, Provider is used for backward compatibility.
func Sync(ctx context.Context, opts Options) (Result, error) {
	var res Result

	// Resolve provider set.
	var providers []WorkProvider
	if len(opts.Providers) > 0 {
		providers = opts.Providers
	} else if opts.Provider != nil {
		providers = []WorkProvider{opts.Provider}
	} else {
		return res, fmt.Errorf("provider is required")
	}

	// Default to FileSpecSource when no spec source is configured.
	if opts.SpecSource == nil {
		opts.SpecSource = FileSpecSource{}
	}

	changes, err := opts.SpecSource.LoadChanges(opts.OpenSpecDir)
	if err != nil {
		return res, err
	}

	for _, c := range changes {
		if opts.Slug != "" && c.Slug != opts.Slug {
			continue
		}

		// Try the Linker first to resolve an issue ref for this change.
		// This is used when the change has no cache entry but can be linked
		// via branch name or other discovery strategy.
		var linkerResult *LinkerResult
		if opts.Linker != nil {
			result, err := opts.Linker.Resolve(ctx, c.Dir)
			if err != nil {
				return res, fmt.Errorf("linker resolve %s: %w", c.Slug, err)
			}
			if result != nil && result.Ref != nil {
				linkerResult = result
			}
		}

		var allFlips []TaskFlip
		var firstRef Ref
		var firstCreated bool
		var firstPriorArt []PriorArtMatch
		var firstClosedDeferred string
		var boardPlan BoardPlan
		providerResults := make([]ProviderResult, 0, len(providers))
		var sliceActions, sliceFailed []string
		var depActions, depFailed []string

		for _, prov := range providers {
			refs, err := LoadRefs(c.Dir)
			if err != nil {
				providerResults = append(providerResults, ProviderResult{
					ProviderName: prov.Name(),
					Slug:         c.Slug,
					Error:        err,
				})
				continue
			}

			key := prov.Name()
			existing, hadRef := refs[key]
			if !hadRef && strings.HasPrefix(key, "github:") {
				if legacy, lok := refs["github"]; lok {
					repo := strings.TrimPrefix(key, "github:")
					if legacyRefMatchesRepo(legacy, repo) {
						existing, hadRef = legacy, true
					}
				}
			}
			var existingPtr *Ref
			if hadRef {
				existingPtr = &existing
			} else if linkerResult != nil && linkerResult.Ref.Provider == key {
				// Linker found a ref but the cache doesn't have one.
				// Only use it if the provider matches — a GitHub ref from
				// the Linker should not be used as a fallback for Beads.
				existingPtr = linkerResult.Ref
			}

			// For providers with an existing issue: reconcile inbound before
			// rendering, so the push carries the merged state.
			if opts.Reconcile && !opts.DryRun && existingPtr != nil {
				resolved, flips, rerr := reconcileTaskState(ctx, prov, &c, existingPtr)
				if rerr != nil {
					providerResults = append(providerResults, ProviderResult{
						ProviderName: prov.Name(),
						Slug:         c.Slug,
						Error:        rerr,
					})
					continue
				}
				existingPtr = resolved
				allFlips = append(allFlips, flips...)
			}

			if err := refreshState(&c); err != nil {
				return res, fmt.Errorf("refresh state: %w", err)
			}

			// Refuse to write to a fork's upstream parent without explicit -repo consent.
			if gp, ok := prov.(*GitHubProvider); ok {
				if refuse, reason, _ := ForkRefusal(ctx, gp.resolved); refuse {
					providerResults = append(providerResults, ProviderResult{
						ProviderName: prov.Name(),
						Slug:         c.Slug,
						Error:        fmt.Errorf("fork refusal: %s", reason),
					})
					continue
				}
			}

			item := WorkItemFor(c, opts.CloseCompleted)
			item.Body = qualifyCrossRepoRefs(linkChangeRefs(item.Body, c.Slug, changeIssueURLs(changes, key)))
			item.ManagedLabels = opts.Labels
			item.Force = opts.Force
			item.CloseReason, item.DuplicateOf, item.CloseComment = opts.CloseReason, opts.DuplicateOf, opts.CloseComment
			if opts.CloseReason != "" && opts.CloseReason != CloseReasonCompleted {
				item.Closed, item.ManageClosed = true, true
			}
			if opts.Slices {
				if _, nests := prov.(SliceProjector); !nests {
					if sec := SlicesSection(ParseSlices(c.TasksMarkdown)); sec != "" {
						item.Body = strings.TrimRight(item.Body, "\n") + "\n\n" + sec
					}
				}
			}
			if existingPtr == nil && c.KindErr != nil {
				fmt.Fprintf(os.Stderr, "specsync: warning: %s: %v; the issue gets no type\n", c.Slug, c.KindErr)
			}
			// Before a create, look for open issues that may already cover this.
			// Advisory: any failure leaves the sync untouched.
			var priorArt []PriorArtMatch
			if existingPtr == nil {
				if lister, ok := prov.(PriorArtLister); ok {
					if open, lerr := lister.OpenIssues(ctx); lerr == nil {
						priorArt = RankPriorArt(c.Title, open, 3)
					}
				}
			}
			if !opts.Force && !opts.DryRun && existingPtr != nil {
				if note := editedBodyNote(ctx, prov, c.Dir, c.Slug, existingPtr); note != "" {
					providerResults = append(providerResults, ProviderResult{
						ProviderName: prov.Name(),
						Slug:         c.Slug,
						Skipped:      note,
					})
					continue
				}
			}
			ref, perr := prov.Push(ctx, item, existingPtr)
			if note := archivedClosedDuplicatesNote(c, perr); note != "" {
				providerResults = append(providerResults, ProviderResult{
					ProviderName: prov.Name(),
					Slug:         c.Slug,
					Skipped:      note,
				})
				continue
			}
			if perr != nil {
				providerResults = append(providerResults, ProviderResult{
					ProviderName: prov.Name(),
					Slug:         c.Slug,
					Error:        perr,
				})
				continue
			}

			// Push may adopt an issue it finds by marker; that is an update.
			created := existingPtr == nil && !ref.Adopted
			if !created {
				priorArt = nil
			}
			if firstRef.URL == "" {
				firstRef = ref
				firstCreated = created
				firstPriorArt = priorArt
				firstClosedDeferred = ref.ClosedDeferred
			}

			if opts.Project.Configured() {
				if bp, ok := prov.(BoardProjector); ok {
					plan, berr := bp.ProjectOntoBoard(ctx, opts.Project, ref, item, opts.DryRun, c.Dir)
					if berr != nil {
						fmt.Fprintf(os.Stderr, "specsync: warning: board projection for %s failed: %v\n", c.Slug, berr)
					} else if boardPlan == (BoardPlan{}) {
						boardPlan = plan
					}
				}
			}

			if opts.DryRun {
				// A dry run must never mutate local state.
			} else {
				// Preserve base state from the reconciled ref so saveRef
				// doesn't overwrite it with a fresh provider ref.
				if existingPtr != nil && existingPtr.Base != "" && ref.Base == "" {
					ref.BaseSHA = existingPtr.BaseSHA
					ref.Base = existingPtr.Base
				}
				// Same for the open/closed base: a provider that asserted nothing
				// this run (or has no notion of closed state) must not erase the
				// claim recorded by an earlier run.
				if existingPtr != nil && ref.BaseClosed == nil {
					ref.BaseClosed = existingPtr.BaseClosed
				}
				if err := saveRef(c.Dir, key, ref); err != nil {
					providerResults = append(providerResults, ProviderResult{
						ProviderName: prov.Name(),
						Slug:         c.Slug,
						Error:        err,
					})
					continue
				}
				if err := saveBodyHash(c.Dir, key, item.Body); err != nil {
					fmt.Fprintf(os.Stderr, "specsync: warning: could not record the issue body for %s: %v\n", c.Slug, err)
				}
			}

			providerResults = append(providerResults, ProviderResult{
				ProviderName:   prov.Name(),
				Slug:           c.Slug,
				URL:            ref.URL,
				Created:        created,
				PriorArt:       priorArt,
				ClosedDeferred: ref.ClosedDeferred,
			})

			if created {
				res.Created++
			} else {
				res.Updated++
			}

			// For providers that just got created: reconcile inbound after the
			// push, because the issue now exists and may have state to merge
			// (e.g., Beads children already closed before the epic was created).
			// For providers with an existing ref: the pre-push reconcile above
			// already handled this (no double-reconcile).
			if created && opts.Reconcile && !opts.DryRun {
				_, flips, rerr := reconcileTaskState(ctx, prov, &c, &ref)
				if rerr != nil {
					continue
				}
				allFlips = append(allFlips, flips...)
				if err := refreshState(&c); err != nil {
					return res, fmt.Errorf("refresh state after post-push reconcile: %w", err)
				}
			}

			if opts.Slices {
				proj, _ := ProjectSlices(ctx, c, ref, prov, opts.DryRun, opts.Labels)
				sliceActions = append(sliceActions, proj.Actions...)
				sliceFailed = append(sliceFailed, proj.Failed...)
			}

			// Reconcile dependency edges with GitHub.
			if gp, ok := prov.(*GitHubProvider); ok && (len(c.BlockedBy) > 0 || len(c.Blocks) > 0) {
				if opts.DryRun {
					depActions = append(depActions, dependencyPreview(c.BlockedBy, c.Blocks)...)
				} else {
					actions, failures := dependencyReport(DepSync(ctx, DepSyncOptions{
						ChangeDir: c.Dir,
						Provider:  gp,
						Ref:       ref,
						BlockedBy: c.BlockedBy,
						Blocks:    c.Blocks,
					}))
					depActions = append(depActions, actions...)
					depFailed = append(depFailed, failures...)
				}
			}
		}

		// No suggestion for archived changes.
		var suggestion string
		if !c.Archived {
			suggestion = titleSuggestion(c.Title)
		}

		res.Items = append(res.Items, ItemResult{
			Slug:               c.Slug,
			URL:                firstRef.URL,
			Created:            firstCreated,
			PriorArt:           firstPriorArt,
			Flips:              allFlips,
			TitleSuggestion:    suggestion,
			BoardConfigured:    opts.Project.Configured(),
			Board:              boardPlan,
			ClosedDeferred:     firstClosedDeferred,
			Providers:          providerResults,
			Slices:             sliceActions,
			SliceFailures:      sliceFailed,
			Dependencies:       depActions,
			DependencyFailures: depFailed,
		})
	}

	return res, nil
}

// dependencyPreview lists the dependency edges a real sync makes sure exist,
// without reading GitHub: a dry run's gh runner executes nothing.
func dependencyPreview(blockedBy, blocks []Ref) []string {
	var lines []string
	for _, r := range blockedBy {
		lines = append(lines, "dependency: ensure blocked by "+depKey(r))
	}
	for _, r := range blocks {
		lines = append(lines, "dependency: ensure blocks "+depKey(r))
	}
	return lines
}

// dependencyReport turns a DepSync outcome into sync output lines: what was
// projected, and each failure. A dependency failure never fails the issue
// push itself; the caller reports it and exits non-zero.
func dependencyReport(res *DepSyncResult, err error) (actions, failures []string) {
	if err != nil {
		return nil, []string{"dependencies: " + err.Error()}
	}
	for _, k := range res.Added {
		if target, ok := strings.CutPrefix(k, "(blocks)"); ok {
			actions = append(actions, "dependency: blocks "+target)
		} else {
			actions = append(actions, "dependency: blocked by "+k)
		}
	}
	for _, k := range res.Removed {
		actions = append(actions, "dependency removed: blocked by "+k)
	}
	for _, k := range res.PulledIn {
		actions = append(actions, "dependency on GitHub only: blocked by "+k+" (add it to links.md to keep it)")
	}
	for _, e := range res.Errors {
		failures = append(failures, "dependency: "+e.Error())
	}
	return actions, failures
}

// wrapSection renders a managed body section inside a native GitHub
// <details> block, collapsed by default, with an HTML-comment marker
// delimiting its content so splitBody can extract it back on pull without
// depending on the visible <summary> label (which is free to change).
// designNotesSection (github.go) reuses this directly so the overflow-to-
// comment string replace stays byte-for-byte in sync with what this renders.
func wrapSection(label, sectionID, content string) string {
	return "<details>\n<summary>" + label + "</summary>\n<!-- specsync:section=" +
		sectionID + " -->\n\n" + strings.TrimSpace(content) + "\n\n</details>"
}

// wrapOpenSection renders the proposal as plain, unfolded text between two
// HTML comments, so a reader sees the why and what first and pull can still
// find where it ends.
func wrapOpenSection(sectionID, content string) string {
	return "<!-- specsync:section=" + sectionID + " -->\n\n" + strings.TrimSpace(content) +
		"\n\n<!-- specsync:end=" + sectionID + " -->"
}

// stripLeadingH1 removes a proposal's leading "# Title" line (and the blank
// line after it), if present. WorkItem.Title already carries the title as
// the issue title, so repeating it inside the (now collapsed) proposal
// section is pure redundancy.
func stripLeadingH1(body string) string {
	lines := strings.Split(body, "\n")
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i]), "# ") {
		return body
	}
	i++
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return strings.Join(lines[i:], "\n")
}

// WorkItemFor renders a Change into the provider-agnostic WorkItem. Sections
// fold in, oldest authoring context to newest, as: Body (proposal) -> ##
// Original ask (historical context) -> ## Design notes (decisions made while
// planning) -> ## Discoveries (findings made while implementing) -> ## Tasks
// -> ## Plan changes -> dependency sections. tasks.md is folded in as a
// checklist; links.md becomes a ## Related section using
// "[owner/repo#N](url)" GitHub autolink format. When closeCompleted is set, a
// change in the complete stage (every task checked, not yet archived) also
// projects as closed, so finishing the last task can retire the issue.
//
// The proposal body, Original ask, Design notes, and Discoveries render
// collapsed (native <details>) so a synced issue shows title + task
// checklist by default — nothing is dropped, it's one click away. Tasks,
// Plan changes, and dependency sections stay visible: they're what a reader
// actually comes to the issue for.
func WorkItemFor(c Change, closeCompleted bool) WorkItem {
	body := wrapOpenSection("proposal", stripLeadingH1(c.Body))
	if strings.TrimSpace(c.OriginalAsk) != "" {
		body = body + "\n\n" + wrapSection("Original ask", "original-ask", c.OriginalAsk)
	}
	if strings.TrimSpace(c.DesignNotes) != "" {
		body = body + "\n\n" + wrapSection("Design notes", "design-notes", c.DesignNotes)
	}
	if strings.TrimSpace(c.Discoveries) != "" {
		body = body + "\n\n" + wrapSection("Discoveries", "discoveries", c.Discoveries)
	}
	if strings.TrimSpace(c.TasksMarkdown) != "" {
		// tasks.md conventionally opens with its own "# Tasks" H1; stripped
		// here so it doesn't duplicate the "## Tasks" heading this renders.
		body = body + "\n\n## Tasks\n\n" + stripLeadingH1(c.TasksMarkdown)
		// Plan changes footer
		tc := countTaskStates(c.TasksMarkdown)
		if tc.Total() > 0 {
			parts := []string{}
			if c.BaselineTasks != nil && tc.Total() > *c.BaselineTasks {
				added := tc.Total() - *c.BaselineTasks
				parts = append(parts, fmt.Sprintf("+%d added", added))
			}
			if tc.Done > 0 {
				parts = append(parts, fmt.Sprintf("%d done", tc.Done))
			}
			if tc.Dropped > 0 {
				parts = append(parts, fmt.Sprintf("%d dropped", tc.Dropped))
			}
			if tc.Moved > 0 {
				parts = append(parts, fmt.Sprintf("%d moved", tc.Moved))
			}
			if len(parts) > 0 {
				body = body + "\n\n## Plan changes\n\n" + strings.Join(parts, " · ")
			}
		}
	}
	if len(c.Links) > 0 || len(c.BlockedBy) > 0 || len(c.Blocks) > 0 {
		body = UpsertDependencySections(body, c.Links, c.BlockedBy, c.Blocks)
	}
	priority := 0
	if c.Priority != nil {
		priority = *c.Priority
	}
	return WorkItem{
		Slug:         c.Slug,
		Title:        c.Title,
		Body:         body,
		DesignNotes:  c.DesignNotes,
		Stage:        c.Stage,
		Priority:     priority,
		Closed:       c.Archived || (closeCompleted && c.Stage == StageComplete),
		ManageClosed: c.Archived || closeCompleted,
		Kind:         c.Kind,
	}
}

// IsChangeComplete reports whether a change is eligible for closing: the
// change is archived or every task in its checklist is checked. This mirrors
// the predicate that -close-completed uses to set WorkItem.Closed, but it
// operates on the Change directly (without a WorkItem) so callers like
// pr-body can decide whether to emit "Closes #N" versus "Part of #N".
func IsChangeComplete(c Change) bool {
	return c.Archived || c.Progress == TaskProgressComplete
}

// legacyRefMatchesRepo reports whether a legacy bare-"github" cache entry
// belongs to the given "owner/repo", by parsing the owner/repo out of its
// issue URL. Unparseable URLs never match: the entry may point anywhere, so
// it must not be edited under a repo-qualified key.
func legacyRefMatchesRepo(ref Ref, repo string) bool {
	r, ok := ghIssueRepo(ref.URL)
	return ok && strings.EqualFold(r, repo)
}

// ghIssueRepo extracts "owner/repo" from a GitHub issue URL. ok is false for
// anything that isn't a github.com URL with an owner, repo, and further path.
func ghIssueRepo(url string) (repo string, ok bool) {
	const prefix = "https://github.com/"
	if !strings.HasPrefix(url, prefix) {
		return "", false
	}
	parts := strings.SplitN(url[len(prefix):], "/", 3)
	if len(parts) < 3 {
		return "", false
	}
	return parts[0] + "/" + parts[1], true
}

// refLabel returns "[owner/repo#N](url)" for GitHub issue URLs so GitHub
// renders them as rich cross-references. Falls back to bare URL otherwise.
func refLabel(ref Ref) string {
	const prefix = "https://github.com/"
	if strings.HasPrefix(ref.URL, prefix) {
		rest := ref.URL[len(prefix):]
		parts := strings.SplitN(rest, "/", 4)
		if len(parts) == 4 && parts[2] == "issues" {
			short := parts[0] + "/" + parts[1] + "#" + parts[3]
			return fmt.Sprintf("[%s](%s)", short, ref.URL)
		}
	}
	return ref.URL
}

// archivedClosedDuplicatesNote returns the skip note for an ambiguous marker
// match that is only history: the change is archived and every issue carrying
// its marker is closed, so there is nothing left to write to either of them.
// Any other error, an active change, or an open (or unread) candidate returns
// "", and the ambiguity stays a failure.
func archivedClosedDuplicatesNote(c Change, err error) string {
	var ambig *AmbiguousMarkerError
	if !c.Archived || !errors.As(err, &ambig) || !ambig.AllClosed() {
		return ""
	}
	urls := make([]string, len(ambig.Candidates))
	for i, cand := range ambig.Candidates {
		urls[i] = cand.URL
	}
	return fmt.Sprintf("archived, and all %d issues carrying its marker are closed (%s); nothing written",
		len(ambig.Candidates), strings.Join(urls, ", "))
}
