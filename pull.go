package specsync

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// PullOptions configures an issue-first pull: reading an existing tracker issue
// and materializing it as a local change.
type PullOptions struct {
	OpenSpecDir string       // path to the spec root (openspec/, beads/, etc.)
	Provider    WorkProvider // must implement IssueReader
	IssueID     string       // provider id of the issue to pull (e.g. "42"); when empty, resolved from branch name
	Slug        string       // change slug; derived from the issue when empty
	DryRun      bool         // when true, render but never touch disk
	Project     BoardTarget  // optional GitHub Projects board; unset = no board operations
	Force       bool         // pull a closed issue instead of refusing it
}

// PullResult reports what a pull produced (or would produce on a dry run).
type PullResult struct {
	Slug     string
	Dir      string
	IssueID  string // resolved issue ID (from -issue flag or branch name)
	IssueURL string
	Proposal string
	Tasks    string
	// StarterTasks is set when the issue carried no tasks and the change has no
	// tasks.md yet, so pull writes (or on a dry run would write) an empty
	// starter file; without one a fresh change fails validate.
	StarterTasks bool
	Links        []string // URLs from the ## Related section, for dry-run display
	OriginalAsk  string   // from ## Original ask section of the issue
	DesignNotes  string   // from ## Design notes section of the issue
	Discoveries  string   // from ## Discoveries section of the issue
	Marker       string   // identity marker upserted into the source issue
	// MarkerPresent reports whether the source issue already carried the marker,
	// i.e. no write was (or would be) needed. Drives the dry-run preview.
	MarkerPresent bool
	// TitleSuggestion is a tighter variant of the issue title, set only when
	// shortenTitle would modify it. Pull writes the title verbatim — rewriting
	// someone else's issue title is not specsync's call — but surfaces the
	// suggestion so the author can tighten the proposal H1 after pulling.
	TitleSuggestion string
	// Board reports the board projection; BoardConfigured is false when no target
	// project was configured (Board is zero and no board calls ran).
	BoardConfigured bool
	Board           BoardPlan
}

// starterTasks is the empty tasks.md pull writes when the issue has no task
// list: it makes a new change pass validate without inventing placeholder
// tasks that the next sync would push to the issue.
const starterTasks = "# Tasks\n\n"

// ReadIssue reads one issue through the provider's IssueReader capability.
func ReadIssue(ctx context.Context, provider WorkProvider, issueID string) (FetchedItem, error) {
	reader, ok := provider.(IssueReader)
	if !ok {
		return FetchedItem{}, fmt.Errorf("provider %q cannot read issues", provider.Name())
	}
	return reader.Get(ctx, strings.TrimSpace(issueID))
}

// CheckIssueOpen refuses a closed issue unless force: work does not start on an
// issue that was closed or abandoned.
func CheckIssueOpen(item FetchedItem, force bool) error {
	if item.Closed && !force {
		return fmt.Errorf("issue %s is closed; nothing was created (pass -force to work on it anyway)", item.URL)
	}
	return nil
}

var fixTitle = regexp.MustCompile(`(?i)^\s*fix\b`)

// IssueBranchType is the branch type an issue implies when -type is not given:
// fix for the issue type Bug, a label naming a bug (bug, type:bug, kind/bug) or
// a title starting with "fix", else feat. Every command that makes a worktree uses it.
func IssueBranchType(item FetchedItem) string {
	if strings.EqualFold(strings.TrimSpace(item.Type), "bug") {
		return "fix"
	}
	for _, l := range item.Labels {
		l = strings.ToLower(strings.TrimSpace(l))
		if i := strings.LastIndexAny(l, ":/"); i >= 0 {
			l = strings.TrimSpace(l[i+1:])
		}
		if l == "bug" {
			return "fix"
		}
	}
	if fixTitle.MatchString(item.Title) {
		return "fix"
	}
	return "feat"
}

// IssueSlug is the change slug Pull derives for an issue when no -change is
// given: the issue's change marker, else its title (see titleSlug; openspecDir
// may be ""). `pull -worktree` names the worktree with it before the pull, so
// the folder matches the change.
func IssueSlug(item FetchedItem, openspecDir string) (string, error) {
	if parent, n, ok := SliceMarker(item.Body); ok {
		return "", fmt.Errorf("issue %s is slice %d of change %q: pull the change's own issue instead", item.URL, n, parent)
	}
	if slug := slugFromMarker(item.Body); slug != "" {
		if !validChangeName.MatchString(slug) {
			return "", fmt.Errorf("issue %s names change %q, which cannot be a folder or branch name; pass -change", item.URL, slug)
		}
		return slug, nil
	}
	slug := titleSlug(openspecDir, item.Title, item.ID)
	if slug == "" {
		return "", fmt.Errorf("could not derive a change name from issue %s; pass -change", item.URL)
	}
	return slug, nil
}

// titleSlug is the slug for an issue title. A change pulled before slugs folded
// accents keeps its name: when openspecDir has a change under the old, unfolded
// slug that is linked to issueID, that is used.
func titleSlug(openspecDir, title, issueID string) string {
	slug, old := slugify(title), unfoldedSlug(title)
	if openspecDir == "" || old == slug || old == "" {
		return slug
	}
	if refs, _ := LoadRefs(filepath.Join(openspecDir, "changes", old)); refsContainIssue(refs, issueID) {
		return old
	}
	return slug
}

// validChangeName is what a change name may be when it also names a folder and a branch.
var validChangeName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Pull materializes a local change from an existing issue. The change
// is linked to the source issue (via a cached ref) so a later push updates that
// same issue instead of creating a duplicate. The provider must implement
// IssueReader.
func Pull(ctx context.Context, opts PullOptions) (PullResult, error) {
	if opts.Provider == nil {
		return PullResult{}, fmt.Errorf("provider is required")
	}
	reader, ok := opts.Provider.(IssueReader)
	if !ok {
		return PullResult{}, fmt.Errorf("provider %q cannot read issues", opts.Provider.Name())
	}

	issueID := strings.TrimSpace(opts.IssueID)
	if issueID == "" {
		if opts.Provider.Name() != "github" && !strings.HasPrefix(opts.Provider.Name(), "github:") {
			return PullResult{}, fmt.Errorf("issue id is required for non-github providers")
		}
		// Resolve issue from branch name (e.g., feat/42-change → #42).
		repo := opts.Provider.Name()
		if strings.HasPrefix(repo, "github:") {
			repo = strings.TrimPrefix(repo, "github:")
		}
		br := NewBranchResolver(repo)
		result, err := br.Resolve(ctx, "")
		if err != nil {
			return PullResult{}, fmt.Errorf("resolve issue from branch: %w", err)
		}
		if result == nil || result.Ref == nil {
			return PullResult{}, fmt.Errorf("could not resolve issue from branch name; specify -issue or use an issue-linked branch (e.g., feat/42-change-name)")
		}
		issueID = result.Ref.ID
	}

	item, err := reader.Get(ctx, issueID)
	if err != nil {
		return PullResult{}, err
	}
	if err := CheckIssueOpen(item, opts.Force); err != nil {
		return PullResult{}, err
	}

	if parent, n, ok := SliceMarker(item.Body); ok {
		return PullResult{}, fmt.Errorf("issue %s is slice %d of change %q: pull the change's own issue instead", item.URL, n, parent)
	}

	slug := opts.Slug
	if slug == "" {
		slug = slugFromMarker(item.Body)
	}
	if slug == "" {
		slug = titleSlug(opts.OpenSpecDir, item.Title, issueID)
	}
	if slug == "" {
		return PullResult{}, fmt.Errorf("could not derive a change name from issue %s; pass -change", opts.IssueID)
	}

	// A slug collision (two issues landing on the same directory — a
	// generated slug and, more rarely, an explicit -change) must not
	// silently overwrite an unrelated change's proposal.md/tasks.md.
	//
	// Two cases are left alone (existing behavior): re-pulling the *same*
	// issue into its own existing directory (the intentional refresh path),
	// and an explicit -change into a directory with no ref cache at all
	// (a hand-authored, never-synced local change — the human named this
	// exact directory, and binding an issue's content into it is the normal
	// spec-first-then-pull flow; see TestPullRecordsTaskBase).
	//
	// A genuine conflict — the directory's ref cache names a *different*
	// issue — refuses an explicit -change (pass a different one, or
	// `specsync adopt`) and suffixes an auto-derived one instead of
	// clobbering the other change. An auto-derived slug colliding with an
	// untracked hand-authored directory is also suffixed, since nothing
	// asked for that specific name.
	if candidateDir := filepath.Join(opts.OpenSpecDir, "changes", slug); dirExists(candidateDir) {
		existing, _ := LoadRefs(candidateDir)
		conflictsWithDifferentIssue := len(existing) > 0 && !refsContainIssue(existing, issueID)
		collidesWithUntrackedDir := len(existing) == 0 && opts.Slug == ""
		if conflictsWithDifferentIssue {
			if opts.Slug != "" {
				return PullResult{}, fmt.Errorf("pull: change %q already exists and is not linked to issue %s; pass a different -change or use `specsync adopt`", slug, issueID)
			}
			slug = nextAvailableSlug(opts.OpenSpecDir, slug)
		} else if collidesWithUntrackedDir {
			slug = nextAvailableSlug(opts.OpenSpecDir, slug)
		}
	}

	proposal, tasks, relatedURLs, origAsk, design, disc := splitBody(item.Body, item.Title)
	// The body may carry only a linked stub for an overflowed design.md;
	// recover the real content from the comment when supported.
	if isDesignNotesStub(design) {
		if reader, ok := opts.Provider.(DesignNotesCommentReader); ok {
			if content, found, rerr := reader.ReadDesignNotesComment(ctx, issueID, slug); rerr == nil && found {
				design = content
			}
		}
	}
	res := PullResult{
		Slug:            slug,
		Dir:             filepath.Join(opts.OpenSpecDir, "changes", slug),
		IssueID:         issueID,
		IssueURL:        item.URL,
		Proposal:        proposal,
		Tasks:           tasks,
		Links:           relatedURLs,
		OriginalAsk:     origAsk,
		DesignNotes:     design,
		Discoveries:     disc,
		Marker:          marker(slug),
		MarkerPresent:   strings.Contains(item.Body, marker(slug)),
		TitleSuggestion: titleSuggestion(item.Title),
	}

	if tasks == "" {
		_, statErr := os.Stat(filepath.Join(res.Dir, "tasks.md"))
		res.StarterTasks = os.IsNotExist(statErr)
	}

	// Project onto the board when a target is configured and the provider supports
	// it. Done for both dry and real runs (the projector makes no mutation on a
	// dry run); skipped entirely when unconfigured.
	res.BoardConfigured = opts.Project.Configured()
	if opts.Project.Configured() {
		if bp, ok := opts.Provider.(BoardProjector); ok {
			pulledItem := WorkItem{Slug: slug, Title: item.Title, Stage: StageActive}
			ref := Ref{Provider: opts.Provider.Name(), ID: item.ID, URL: item.URL}
			changeDir := filepath.Join(opts.OpenSpecDir, "changes", slug)
			plan, perr := bp.ProjectOntoBoard(ctx, opts.Project, ref, pulledItem, opts.DryRun, changeDir)
			if perr != nil {
				return PullResult{}, perr
			}
			res.Board = plan
		}
	}

	if opts.DryRun {
		return res, nil
	}

	if err := os.MkdirAll(res.Dir, 0o755); err != nil {
		return PullResult{}, fmt.Errorf("create change dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(res.Dir, "proposal.md"), []byte(proposal), 0o644); err != nil {
		return PullResult{}, fmt.Errorf("write proposal: %w", err)
	}
	if tasks != "" {
		if err := os.WriteFile(filepath.Join(res.Dir, "tasks.md"), []byte(tasks), 0o644); err != nil {
			return PullResult{}, fmt.Errorf("write tasks: %w", err)
		}
		// Save baseline task count for tracking added tasks later.
		tc := countTaskStates(tasks)
		baseline := tc.Total()
		meta, _ := LoadChangeMetadata(res.Dir)
		if meta == nil {
			meta = &ChangeMetadata{}
		}
		meta.BaselineTaskCount = &baseline
		if err := SaveChangeMetadata(res.Dir, *meta); err != nil {
			return PullResult{}, fmt.Errorf("save baseline task count: %w", err)
		}
	}
	if res.StarterTasks {
		if err := os.WriteFile(filepath.Join(res.Dir, "tasks.md"), []byte(starterTasks), 0o644); err != nil {
			return PullResult{}, fmt.Errorf("write tasks: %w", err)
		}
	}
	// Preserve Related links as links.md so the next push renders them.
	if len(relatedURLs) > 0 {
		var refs []Ref
		for _, u := range relatedURLs {
			if r := refFromURL(u); r != nil {
				refs = append(refs, *r)
			}
		}
		if err := saveLinksToMD(res.Dir, opts.OpenSpecDir, refs); err != nil {
			return PullResult{}, fmt.Errorf("write links.md: %w", err)
		}
	}
	// Save original ask from the first pull (never overwritten on re-pull).
	// On first pull the issue won't have ## Original ask yet, so we seed it
	// from the proposal. On re-pull we strip it but never overwrite the file.
	askPath := filepath.Join(res.Dir, "original-ask.md")
	if _, err := os.Stat(askPath); os.IsNotExist(err) {
		// Use the rendered original ask if available, otherwise the proposal.
		askContent := res.OriginalAsk
		if askContent == "" {
			askContent = res.Proposal
		}
		if err := os.WriteFile(askPath, []byte(askContent), 0o644); err != nil {
			return PullResult{}, fmt.Errorf("write original-ask: %w", err)
		}
	}
	// Write-once, like original-ask.md, unlike discoveries.md: local
	// design.md may already be richer than what synced (mid-edit), so a
	// pull must never clobber it once it exists. Unlike original-ask.md,
	// it's not seeded from the proposal — most changes have no design.md.
	if res.DesignNotes != "" {
		designPath := filepath.Join(res.Dir, "design.md")
		if _, err := os.Stat(designPath); os.IsNotExist(err) {
			if err := os.WriteFile(designPath, []byte(res.DesignNotes), 0o644); err != nil {
				return PullResult{}, fmt.Errorf("write design notes: %w", err)
			}
		}
	}
	// Save discoveries from the issue (appended, not overwritten, to preserve local notes).
	if res.Discoveries != "" {
		discPath := filepath.Join(res.Dir, "discoveries.md")
		existing, _ := os.ReadFile(discPath)
		if len(existing) == 0 {
			if err := os.WriteFile(discPath, []byte(res.Discoveries), 0o644); err != nil {
				return PullResult{}, fmt.Errorf("write discoveries: %w", err)
			}
		}
	}
	// Link the change to the source issue so the next push updates it.
	ref := Ref{Provider: opts.Provider.Name(), ID: item.ID, URL: item.URL}
	// Carry the merge bases forward: a re-pull links the change, it does not reset
	// its history. Building a bare ref here used to drop both of them.
	//
	// For open/closed, losing the base silently revokes specsync's license to
	// reopen an item it closed itself. We deliberately do NOT seed it from
	// item.Closed — adopting the observed remote state would license undoing a
	// close specsync never made, which is the clobber the base exists to prevent.
	if prior, err := LoadRefs(res.Dir); err == nil {
		if p, ok := prior[opts.Provider.Name()]; ok {
			ref.BaseClosed = p.BaseClosed
			ref.Base, ref.BaseSHA = p.Base, p.BaseSHA
		}
	}
	// The task base is different: when pull wrote tasks.md from the issue body,
	// local and remote are now *identical*, and that is precisely what a merge base
	// records — so the pulled content becomes the new base rather than being
	// carried over stale. This is what lets the next sync run a real three-way
	// merge; with no base it falls back to a monotonic union, where a task
	// unchecked on the issue can never propagate back. When the issue carried no
	// "## Tasks" section, tasks.md was left untouched and the prior base still
	// describes it, so it stands.
	if tasks != "" {
		ref.Base, ref.BaseSHA = tasks, taskSHA(tasks)
	}
	if err := saveRef(res.Dir, opts.Provider.Name(), ref); err != nil {
		return PullResult{}, err
	}
	if err := saveBodyHash(res.Dir, opts.Provider.Name(), item.Body); err != nil {
		return PullResult{}, fmt.Errorf("record the pulled issue body: %w", err)
	}
	// The pulled issue is no longer an idea: drop the stage:intake label `idea` set. stage:active is not
	// added here; a sync with -labels adds the stage, and without it nothing would ever remove it.
	if la, ok := opts.Provider.(LabelApplier); ok {
		for _, lbl := range item.Labels {
			if lbl == "stage:intake" {
				if err := la.ApplyLabelDelta(ctx, item.ID, nil, []string{"stage:intake"}); err != nil {
					fmt.Fprintf(os.Stderr, "specsync: warning: could not remove stage:intake: %v\n", err)
				}
				break
			}
		}
	}
	// Persist the identity marker into the source issue so the link is durable:
	// even if the ref cache is deleted, a later sync rediscovers it via Find.
	if mw, ok := opts.Provider.(IssueMarkerWriter); ok {
		if _, err := mw.EnsureMarker(ctx, item.ID, slug, item.Body); err != nil {
			return PullResult{}, fmt.Errorf("persist identity marker: %w", err)
		}
	}
	return res, nil
}

// extractSection pulls a WorkItemFor-rendered <details> block out of body by
// its "<!-- specsync:section=ID -->" marker, returning the block's inner
// content and body with the whole <details>...</details> block (including
// its wrapper tags) removed. found is false when the marker isn't present —
// the section was rendered by an older specsync as a bare "## Heading"
// instead, which the caller falls back to parsing the legacy way.
func extractSection(body, id string) (content, remainder string, found bool) {
	marker := "<!-- specsync:section=" + id + " -->"
	mi := strings.Index(body, marker)
	if mi < 0 {
		return "", body, false
	}
	endMarker := "<!-- specsync:end=" + id + " -->"
	if ei := strings.Index(body[mi:], endMarker); ei >= 0 && !strings.Contains(body[mi:mi+ei], "</details>") {
		end := mi + ei
		content = strings.TrimSpace(body[mi+len(marker) : end])
		return content, body[:mi] + body[end+len(endMarker):], true
	}
	open := strings.LastIndex(body[:mi], "<details>")
	if open < 0 {
		open = mi
	}
	closeRel := strings.Index(body[mi:], "</details>")
	if closeRel < 0 {
		return "", body, false
	}
	closeIdx := mi + closeRel
	content = strings.TrimSpace(body[mi+len(marker) : closeIdx])
	remainder = body[:open] + body[closeIdx+len("</details>"):]
	return content, remainder, true
}

// splitBody separates an issue body into proposal, tasks, related-issue URLs,
// original ask, design notes, and discoveries. It drops the specsync identity
// marker and the managed sections (## Tasks, ## Related, ## Original ask,
// ## Design notes, ## Discoveries, ## Plan changes), and guarantees the
// proposal opens with an H1 derived from the issue title. This is the inverse
// of WorkItemFor rendering.
//
// Proposal, Original ask, Design notes, and Discoveries are extracted
// primarily by their "<!-- specsync:section=X -->" marker (the collapsed
// <details> format); bodies synced by an older specsync — bare "## Original
// ask" etc. headings, no <details> — fall back to the legacy line-based parse
// below, so pulling an issue that hasn't been re-synced yet still works. A
// design-notes section that overflowed to a linked comment renders as a
// short stub with neither the marker nor real content, so it naturally
// yields an empty designNotes here — callers needing the overflowed content
// use the comment-reading path (ReadDesignNotesComment) instead.
func splitBody(body, title string) (proposal, tasks string, relatedURLs []string, originalAsk, designNotes, discoveries string) {
	body = unlinkChangeRefs(body)
	propNew, body, haveProp := extractSection(body, "proposal")
	askNew, body, haveAsk := extractSection(body, "original-ask")
	designNew, body, haveDesign := extractSection(body, "design-notes")
	discNew, body, haveDisc := extractSection(body, "discoveries")

	var prop, tsk, ask, design, disc []string
	inTasks := false
	inRelated := false
	inOriginalAsk := false
	inDesignNotes := false
	inDiscoveries := false
	inPlanChanges := false
	resetSections := func() {
		inTasks = false
		inRelated = false
		inOriginalAsk = false
		inDesignNotes = false
		inDiscoveries = false
		inPlanChanges = false
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "<!-- specsync:change=") {
			continue
		}
		trimmed := strings.TrimSpace(line)
		// Check managed section headers first — they can appear even while
		// inside another managed section (e.g. ## Tasks after ## Original ask).
		switch trimmed {
		case "## Tasks":
			resetSections()
			inTasks = true
			continue
		case "## Related":
			resetSections()
			inRelated = true
			continue
		case "## Original ask":
			resetSections()
			inOriginalAsk = true
			continue
		case "## Design notes":
			resetSections()
			inDesignNotes = true
			continue
		case "## Discoveries":
			resetSections()
			inDiscoveries = true
			continue
		case "## Plan changes":
			resetSections()
			inPlanChanges = true
			continue
		}
		// A new (non-managed) H2 ends the current managed section and returns
		// to proposal content.
		if strings.HasPrefix(trimmed, "## ") {
			resetSections()
			prop = append(prop, line)
			continue
		}
		switch {
		case inTasks:
			tsk = append(tsk, line)
		case inRelated:
			// Collect URLs from "- [label](url)" or "- url" entries.
			if strings.HasPrefix(trimmed, "- ") {
				entry := strings.TrimSpace(trimmed[2:])
				if u := extractURL(entry); u != "" {
					relatedURLs = append(relatedURLs, u)
				}
			}
		case inOriginalAsk:
			ask = append(ask, line)
		case inDesignNotes:
			design = append(design, line)
		case inDiscoveries:
			disc = append(disc, line)
		case inPlanChanges:
			// discard plan changes footer content
		default:
			prop = append(prop, line)
		}
	}

	if haveProp {
		proposal = strings.TrimSpace(propNew)
	} else {
		proposal = strings.TrimSpace(strings.Join(prop, "\n"))
	}
	if !startsWithH1(proposal) {
		h1 := "# " + strings.TrimSpace(title)
		if proposal == "" {
			proposal = h1
		} else {
			proposal = h1 + "\n\n" + proposal
		}
	}
	proposal += "\n"

	tasks = strings.TrimSpace(strings.Join(tsk, "\n"))
	if tasks != "" {
		tasks += "\n"
	}
	if haveAsk {
		originalAsk = strings.TrimSpace(askNew)
	} else {
		originalAsk = strings.TrimSpace(strings.Join(ask, "\n"))
	}
	if originalAsk != "" {
		originalAsk += "\n"
	}
	if haveDesign {
		designNotes = strings.TrimSpace(designNew)
	} else {
		designNotes = strings.TrimSpace(strings.Join(design, "\n"))
	}
	if designNotes != "" {
		designNotes += "\n"
	}
	if haveDisc {
		discoveries = strings.TrimSpace(discNew)
	} else {
		discoveries = strings.TrimSpace(strings.Join(disc, "\n"))
	}
	if discoveries != "" {
		discoveries += "\n"
	}
	return proposal, tasks, relatedURLs, originalAsk, designNotes, discoveries
}

// extractURL pulls the href out of "[label](url)" or returns the string as-is
// if it looks like a bare URL.
func extractURL(s string) string {
	if strings.HasPrefix(s, "[") {
		if i := strings.Index(s, "]("); i >= 0 {
			rest := s[i+2:]
			if j := strings.Index(rest, ")"); j >= 0 {
				return rest[:j]
			}
		}
	}
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return s
	}
	return ""
}

// startsWithH1 reports whether the first non-blank line is a markdown H1.
func startsWithH1(md string) bool {
	for _, line := range strings.Split(md, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		return strings.HasPrefix(t, "# ")
	}
	return false
}

var sliceMarkerSlug = regexp.MustCompile(`^(.+):slice-(\d+)$`)

// SliceMarker reports whether body carries the identity marker of a slice's
// child issue (`specsync:change=<slug>:slice-<n>`), and which change and slice.
func SliceMarker(body string) (changeSlug string, n int, ok bool) {
	m := sliceMarkerSlug.FindStringSubmatch(rawMarkerSlug(body))
	if m == nil {
		return "", 0, false
	}
	n, _ = strconv.Atoi(m[2])
	return m[1], n, true
}

// slugFromMarker returns the change slug encoded in a specsync identity
// marker, or "". A slice's marker names no change of its own, so it yields "".
func slugFromMarker(body string) string {
	slug := rawMarkerSlug(body)
	if sliceMarkerSlug.MatchString(slug) {
		return ""
	}
	return slug
}

func rawMarkerSlug(body string) string {
	const open = "<!-- specsync:change="
	for {
		i := strings.Index(body, open)
		if i < 0 {
			return ""
		}
		body = body[i+len(open):]
		j := strings.Index(body, "-->")
		if j < 0 {
			return ""
		}
		// An empty marker (left by older related-link edits) is no identity: look further.
		if slug := strings.TrimSpace(body[:j]); slug != "" {
			return slug
		}
		body = body[j:]
	}
}

// MarkerSlug is the change slug of the first non-empty identity marker in an
// issue body, or "" when the issue carries none.
func MarkerSlug(body string) string { return rawMarkerSlug(body) }

// maxSlugLen caps a generated slug's length. Long enough for
// add-agent-help-command-style names with room to spare, short enough to
// type as a -change flag and to keep in every log line and path. Applies to
// the slug itself, not to a prefix a caller adds afterward (e.g. epic.go's
// "epic:" marker prefix) — the prefix is fixed overhead, not part of the
// generated name.
const maxSlugLen = 48

// slugify turns a title into a kebab-case slug: lowercase, Latin letters with
// diacritics folded to their base letter (å→a, ö→o, é→e, ß→ss), each run of
// other characters collapsed to a single hyphen and trimmed, then capped at
// maxSlugLen.
func slugify(s string) string { return slugWith(s, true) }

// unfoldedSlug is the slug specsync derived before it folded diacritics, where
// every such letter was a separator. Lookups also try it, so identities made
// with it keep resolving.
func unfoldedSlug(s string) string { return slugWith(s, false) }

func slugWith(s string, fold bool) string {
	var b strings.Builder
	pendingHyphen := false
	write := func(r rune) {
		if pendingHyphen && b.Len() > 0 {
			b.WriteByte('-')
		}
		pendingHyphen = false
		b.WriteRune(r)
	}
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			write(r)
		case fold && unicode.Is(unicode.Mn, r):
			// A combining mark of a decomposed letter (o + U+0308) belongs to the letter before it.
		case fold && latinFold[r] != "":
			for _, c := range latinFold[r] {
				write(c)
			}
		default:
			pendingHyphen = true
		}
	}
	return capSlug(b.String(), maxSlugLen)
}

// latinFold maps lowercase Latin letters with diacritics, and the ligatures and
// letters with no decomposition (ø, æ, ß, ł), to ASCII. Letters it does not
// list, such as other scripts, still separate words as before.
var latinFold = func() map[rune]string {
	m := map[rune]string{}
	for base, letters := range map[string]string{
		// Latin-1, Latin Extended-A and B (Romanian ș ț), and the Vietnamese
		// letters of Latin Extended Additional.
		"a": "àáâãäåāăąạảấầẩẫậắằẳẵặ", "c": "çćĉċč", "d": "ďđð", "e": "èéêëēĕėęěẹẻẽếềểễệ", "g": "ĝğġģ", "h": "ĥħ",
		"i": "ìíîïĩīĭįıỉị", "j": "ĵ", "k": "ķ", "l": "ĺļľŀł", "n": "ñńņňŉ", "o": "òóôõöøōŏőơọỏốồổỗộớờởỡợ",
		"r": "ŕŗř", "s": "śŝşšſș", "t": "ţťŧț", "u": "ùúûüũūŭůűųưụủứừửữự", "w": "ŵ", "y": "ýÿŷỳỵỷỹ", "z": "źżž",
		"ae": "æ", "oe": "œ", "ss": "ß", "th": "þ", "ng": "ŋ", "ij": "ĳ",
	} {
		for _, r := range letters {
			m[r] = base
		}
	}
	return m
}()

// capSlug truncates s to at most max characters, preferring a word boundary
// (the last hyphen at or before the cut) so truncation never splits a word.
// When the first word alone exceeds max, it hard-truncates instead of
// returning "" — an empty slug is treated as failure by every caller.
func capSlug(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := s[:max]
	if i := strings.LastIndexByte(cut, '-'); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, "-")
}

// dirExists reports whether path exists (any type), for the pull collision
// guard above.
func dirExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// refsContainIssue reports whether any cached ref in refs points at issueID —
// i.e. the existing directory tracks the very issue being pulled, making this
// an intentional refresh rather than a collision.
func refsContainIssue(refs map[string]Ref, issueID string) bool {
	for _, r := range refs {
		if r.ID == issueID {
			return true
		}
	}
	return false
}

// nextAvailableSlug finds the first "<base>-2", "<base>-3", ... whose change
// directory doesn't exist yet, trimming base to keep the result within
// maxSlugLen when the numeric suffix would otherwise push it over.
func nextAvailableSlug(openspecDir, base string) string {
	for i := 2; i < 1000; i++ {
		suffix := fmt.Sprintf("-%d", i)
		candidate := base + suffix
		if len(candidate) > maxSlugLen {
			candidate = capSlug(base, maxSlugLen-len(suffix)) + suffix
		}
		if !dirExists(filepath.Join(openspecDir, "changes", candidate)) {
			return candidate
		}
	}
	// Exhausted a generous range of suffixes — fall back to the last one
	// tried rather than looping forever; pull will simply overwrite it,
	// same as today's pre-existing behavior.
	return fmt.Sprintf("%s-999", base)
}
