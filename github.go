package specsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// PRState holds the state of a single pull request.
type PRState struct {
	Number      int    `json:"number"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	HeadRefName string `json:"headRefName"`
	Body        string `json:"body"`
	Merged      bool   `json:"merged"`
}

// GitHubProvider projects changes onto GitHub Issues using the `gh` CLI. It
// holds no GitHub SDK dependency; everything is shelled out, which keeps this
// package free of network/auth code and easy to fake in tests by swapping run.
type GitHubProvider struct {
	resolved ResolvedRepo // resolved repo and rule; zero = not yet resolved
	explicit string       // -repo flag; empty if not set
	// run executes gh and returns trimmed stdout. Overridable in tests.
	run func(ctx context.Context, args ...string) (string, error)

	// nameOnce memoizes the canonical cache key so Name() resolves the concrete
	// repo (auto-detect included) exactly once instead of on every call.
	nameOnce sync.Once
	name     string

	// boardMu guards boardCache, which memoizes a target board's resolved node id
	// and Status schema per run so repeated projections don't re-query the schema.
	boardMu    sync.Mutex
	boardCache map[string]*boardSchema

	// changeRequestLimit overrides the page size of ChangeRequests; 0 = default.
	changeRequestLimit int

	// Kinds maps kinds to issue type names and kind labels (zero = defaults).
	Kinds KindConfig

	// typesOnce memoizes the repo's enabled issue types for the run.
	typesOnce sync.Once
	types     []string

	// notices receives one-line classification notices; nil = os.Stderr.
	notices io.Writer
}

// NewGitHubProvider returns a provider that drives the real `gh` binary,
// resolving the target repo explicitly (explicit flag → gh-set-default → origin).
func NewGitHubProvider() *GitHubProvider {
	return &GitHubProvider{run: runGH}
}

// NewGitHubProviderWithRepo returns a provider targeting an explicit repo
// ("owner/name") instead of resolving it. The ref cache key becomes
// "github:owner/name" so cross-repo refs coexist in one refs.json.
func NewGitHubProviderWithRepo(repo string) *GitHubProvider {
	return &GitHubProvider{explicit: repo, run: runGH}
}

// NewGitHubProviderFunc returns a provider driven by the given runner instead of
// the real `gh` binary. Used for dry-runs and tests.
func NewGitHubProviderFunc(run func(ctx context.Context, args ...string) (string, error)) *GitHubProvider {
	return &GitHubProvider{run: run}
}

func NewGitHubProviderFuncWithRepo(repo string, run func(ctx context.Context, args ...string) (string, error)) *GitHubProvider {
	return &GitHubProvider{explicit: repo, run: run}
}

// GHError is a failed gh run. Stdout is kept apart from the combined output
// because some failures still carry a usable answer: `gh api graphql` exits
// non-zero when the response holds any error, even beside partial data.
type GHError struct {
	Args   []string
	Err    error
	Stdout string // what gh wrote to standard output
	Output string // standard output and error, interleaved
}

func (e *GHError) Error() string {
	return fmt.Sprintf("gh %s: %v\n%s", strings.Join(e.Args, " "), e.Err, e.Output)
}

func (e *GHError) Unwrap() error { return e.Err }

// lockedWriter lets standard output and error share one buffer safely.
type lockedWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func runGH(ctx context.Context, args ...string) (string, error) {
	var mu sync.Mutex
	var combined, stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Stdout = io.MultiWriter(&stdout, lockedWriter{&mu, &combined})
	cmd.Stderr = lockedWriter{&mu, &combined}
	if err := cmd.Run(); err != nil {
		return "", &GHError{Args: args, Err: err, Stdout: stdout.String(), Output: combined.String()}
	}
	return strings.TrimSpace(combined.String()), nil
}

// Name is the ref-cache key. It resolves the concrete target repo — from -repo
// or, failing that, the git-remote auto-detect gh itself would use — and keys
// canonically as "github:owner/repo". Two providers aimed at the same repo thus
// share one key, whichever way the repo was supplied, so a ref cached by `pull`
// is found by a later auto-detected `sync`. Resolution is memoized because it
// shells out; when the repo can't be resolved it degrades to the bare "github".
func (p *GitHubProvider) Name() string {
	p.nameOnce.Do(func() {
		p.name = p.resolveKey(context.Background())
	})
	return p.name
}

func (p *GitHubProvider) resolveKey(ctx context.Context) string {
	repo, _ := p.resolveRepo(ctx)
	if repo == "" {
		return "github"
	}
	return "github:" + repo
}

// resolveRepo returns the repo string, resolving explicitly if needed.
func (p *GitHubProvider) resolveRepo(ctx context.Context) (string, RepoRule) {
	if p.resolved.Repo != "" {
		return p.resolved.Repo, p.resolved.Rule
	}
	resolver := NewRepoResolverFunc(p.explicit, p.run)
	resolved, err := resolver.Resolve(ctx)
	if err != nil {
		// Degrade: use gh auto-detect as fallback.
		if out, err2 := p.run(ctx, "repo", "view", "--json", "nameWithOwner", "-q", ".nameWithOwner"); err2 == nil {
			resolved = ResolvedRepo{Repo: strings.TrimSpace(out), Rule: RuleDefault}
		}
	}
	p.resolved = resolved
	return resolved.Repo, resolved.Rule
}

// Resolve resolves the target repo and returns it with the rule that selected it.
// Call this before any write to verify the target.
func (p *GitHubProvider) Resolve(ctx context.Context) (ResolvedRepo, error) {
	repo, rule := p.resolveRepo(ctx)
	return ResolvedRepo{Repo: repo, Rule: rule}, nil
}

// CheckForkDivergence returns (divergent, upstreamRepo) if origin and upstream
// name different repos. Returns false when the user explicitly named the repo
// via -repo (their choice) or when there's no upstream.
func (p *GitHubProvider) CheckForkDivergence(ctx context.Context) (bool, string, error) {
	repo, rule := p.resolveRepo(ctx)
	return IsForkDivergence(ctx, ResolvedRepo{Repo: repo, Rule: rule})
}

// repoFlag returns ["--repo", "owner/name"] with the resolved repo.
// Unlike the old behavior, this always returns a flag — gh never auto-detects.
func (p *GitHubProvider) repoFlag() []string {
	repo, _ := p.resolveRepo(context.Background())
	if repo == "" {
		return nil
	}
	return []string{"--repo", repo}
}

// Get reads an existing issue so it can be pulled into a local change. It
// satisfies the IssueReader capability, enabling the issue-first flow.
func (p *GitHubProvider) Get(ctx context.Context, id string) (FetchedItem, error) {
	args := append([]string{"issue", "view", id}, p.repoFlag()...)
	out, err := p.run(ctx, append(args, "--json", "number,url,title,body,state,labels,issueType")...)
	if err != nil && (strings.Contains(err.Error(), "Unknown JSON field") ||
		strings.Contains(err.Error(), "issueType") && strings.Contains(err.Error(), "doesn't exist")) {
		// A gh, or a GitHub Enterprise Server, too old to know issue types: read the issue without one.
		out, err = p.run(ctx, append(args, "--json", "number,url,title,body,state,labels")...)
	}
	if err != nil {
		return FetchedItem{}, err
	}
	var v struct {
		Number int    `json:"number"`
		URL    string `json:"url"`
		Title  string `json:"title"`
		Body   string `json:"body"`
		State  string `json:"state"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		IssueType *struct {
			Name string `json:"name"`
		} `json:"issueType"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return FetchedItem{}, fmt.Errorf("parse gh issue view: %w", err)
	}
	item := FetchedItem{
		ID:     fmt.Sprintf("%d", v.Number),
		URL:    v.URL,
		Title:  v.Title,
		Body:   v.Body,
		Closed: strings.EqualFold(v.State, "closed"),
	}
	if v.IssueType != nil {
		item.Type = v.IssueType.Name
	}
	for _, l := range v.Labels {
		item.Labels = append(item.Labels, l.Name)
	}
	return item, nil
}

// marker is the durable identity anchor embedded in the issue body. The ref
// cache is only an optimization; this marker lets Find rebuild it from scratch.
func marker(slug string) string { return fmt.Sprintf("<!-- specsync:change=%s -->", slug) }

func (p *GitHubProvider) renderBody(item WorkItem) string {
	if item.Slug == "" {
		// An issue no change owns carries no marker: an empty one would be an identity of its own.
		return item.Body
	}
	return marker(item.Slug) + "\n\n" + item.Body
}

// GitHubBodyLimit is GitHub's issue/PR body size limit, in characters.
const GitHubBodyLimit = 65536

// oversizedBodyError explains a body over GitHubBodyLimit: which change, how
// big, the limit, the largest section, and what to do about it.
func oversizedBodyError(slug, body string) error {
	name, size := largestBodyPart(body)
	return fmt.Errorf("%s: issue body is %d characters, over GitHub's %d limit (largest part: %s, %d characters). "+
		"Split the change into smaller ones, or move finished task detail out of tasks.md and long notes into design.md",
		slug, len(body), GitHubBodyLimit, name, size)
}

// largestBodyPart splits a rendered body at its <!-- specsync:section=NAME -->
// markers and returns the biggest part. Text before the first marker is the
// task checklist.
func largestBodyPart(body string) (string, int) {
	const open = "<!-- specsync:section="
	name, best := "task checklist", 0
	cur, start := "task checklist", 0
	flush := func(end int) {
		if end-start > best {
			name, best = cur, end-start
		}
	}
	for i := 0; ; {
		j := strings.Index(body[i:], open)
		if j < 0 {
			break
		}
		j += i
		flush(j)
		k := strings.Index(body[j:], " -->")
		if k < 0 {
			break
		}
		cur, start = body[j+len(open):j+k], j
		i = j + k
	}
	flush(len(body))
	return name, best
}

// designCommentMarker is the identity anchor for design.md's overflow
// comment, distinct from the issue-body marker so an idempotent upsert can
// find the same comment again instead of duplicating it.
func designCommentMarker(slug string) string {
	return fmt.Sprintf("<!-- specsync:change=%s:design -->", slug)
}

// designNotesSection is the exact substring WorkItemFor inlines into Body
// when design.md is non-empty, so Push's overflow check is a plain replace.
// Delegates to wrapSection (sync.go) rather than duplicating its format, so
// the two can never drift out of byte-for-byte sync with each other.
func designNotesSection(designNotes string) string {
	return "\n\n" + wrapSection("Design notes", "design-notes", designNotes)
}

// designNotesStub replaces designNotesSection when it overflows to a
// comment. url is "" until the comment exists (the create-new-issue path
// renders it once without a link, then edits the issue again once known).
func designNotesStub(url string) string {
	if url == "" {
		return "\n\n## Design notes\n\n_Too large to inline — design notes comment pending._"
	}
	return "\n\n## Design notes\n\n_Too large to inline — see [design notes comment](" + url + ")._"
}

// designCommentStaleBody is what an overflow comment is rewritten to once
// design.md moves back inline — marked stale, not deleted.
func designCommentStaleBody(slug string) string {
	return designCommentMarker(slug) + "\n\n_Design notes moved back into the issue body; this comment is no longer current._"
}

const designCommentStaleNote = "moved back into the issue body"

const designNotesStubMarker = "Too large to inline"

func isDesignNotesStub(text string) bool {
	return strings.Contains(text, designNotesStubMarker)
}

// ReadDesignNotesComment reads back design.md's overflow comment for
// issueID, satisfying DesignNotesCommentReader. found is false when no such
// comment exists, or it's marked stale (content already moved into the body).
func (p *GitHubProvider) ReadDesignNotesComment(ctx context.Context, issueID, slug string) (string, bool, error) {
	_, _, body, found, err := p.findDesignComment(ctx, issueID, slug)
	if err != nil || !found {
		return "", false, err
	}
	if strings.Contains(body, designCommentStaleNote) {
		return "", false, nil
	}
	content := strings.TrimSpace(strings.TrimPrefix(body, designCommentMarker(slug)))
	if content != "" {
		content += "\n"
	}
	return content, true, nil
}

// findDesignComment locates the marked design-notes comment on issue num,
// returning its GraphQL node id (for in-place edits), URL, and body.
func (p *GitHubProvider) findDesignComment(ctx context.Context, num, slug string) (id, url, body string, found bool, err error) {
	args := append([]string{"issue", "view", num}, p.repoFlag()...)
	args = append(args, "--json", "comments")
	out, err := p.run(ctx, args...)
	if err != nil {
		return "", "", "", false, err
	}
	var v struct {
		Comments []struct {
			ID   string `json:"id"`
			URL  string `json:"url"`
			Body string `json:"body"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return "", "", "", false, fmt.Errorf("parse issue comments: %w", err)
	}
	want := designCommentMarker(slug)
	for _, c := range v.Comments {
		if strings.Contains(c.Body, want) {
			return c.ID, c.URL, c.Body, true, nil
		}
	}
	return "", "", "", false, nil
}

// upsertDesignComment creates or updates the marked design-notes comment on
// issue num, returning its URL. Idempotent: a re-sync with the same content
// finds and edits the same comment via its marker rather than creating a
// duplicate.
func (p *GitHubProvider) upsertDesignComment(ctx context.Context, num, slug, content string) (string, error) {
	body := designCommentMarker(slug) + "\n\n" + content
	id, url, _, found, err := p.findDesignComment(ctx, num, slug)
	if err != nil {
		return "", err
	}
	if found {
		if err := p.updateIssueComment(ctx, id, body); err != nil {
			return "", err
		}
		return url, nil
	}
	args := append([]string{"issue", "comment", num}, p.repoFlag()...)
	args = append(args, "--body", body)
	return p.run(ctx, args...)
}

// markDesignCommentStale rewrites an overflow comment once to note that
// design.md moved back inline; a no-op if already marked.
func (p *GitHubProvider) markDesignCommentStale(ctx context.Context, num, slug string) error {
	id, _, body, found, err := p.findDesignComment(ctx, num, slug)
	if err != nil || !found {
		return err
	}
	if strings.Contains(body, designCommentStaleNote) {
		return nil
	}
	return p.updateIssueComment(ctx, id, designCommentStaleBody(slug))
}

// updateIssueComment edits an existing issue comment in place by its GraphQL
// node id.
func (p *GitHubProvider) updateIssueComment(ctx context.Context, nodeID, body string) error {
	mutation := `
		mutation($id: ID!, $body: String!) {
			updateIssueComment(input: {id: $id, body: $body}) {
				clientMutationId
			}
		}
	`
	return p.graphql(ctx, "updateIssueComment", mutation, nil, "-f", "id="+nodeID, "-f", "body="+body)
}

// syncDesignComment upserts the design-notes overflow comment on issue num
// and patches the placeholder stub in *body with the comment's real link,
// now that its URL is known.
func (p *GitHubProvider) syncDesignComment(ctx context.Context, num string, item WorkItem, body *string) error {
	url, err := p.upsertDesignComment(ctx, num, item.Slug, item.DesignNotes)
	if err != nil {
		return err
	}
	*body = strings.Replace(*body, designNotesStub(""), designNotesStub(url), 1)
	return nil
}

// EnsureMarker upserts the identity marker into issue id's body so the link
// survives loss of the local ref cache: a later sync rediscovers the issue via
// Find. Idempotent — a body already carrying the marker is left untouched and no
// gh write happens. It satisfies the IssueMarkerWriter capability used by pull.
func (p *GitHubProvider) EnsureMarker(ctx context.Context, id, slug, body string) (bool, error) {
	if strings.Contains(body, marker(slug)) {
		return false, nil
	}
	args := append([]string{"issue", "edit", id}, p.repoFlag()...)
	args = append(args, "--body", marker(slug)+"\n\n"+body)
	if _, err := p.run(ctx, args...); err != nil {
		return false, err
	}
	return true, nil
}

func (p *GitHubProvider) Push(ctx context.Context, item WorkItem, existing *Ref) (Ref, error) {
	body := p.renderBody(item)

	// Oversized design.md moves to a linked comment instead of the body.
	designOverflow := strings.TrimSpace(item.DesignNotes) != "" && len(body) > GitHubBodyLimit
	if designOverflow {
		body = strings.Replace(body, designNotesSection(item.DesignNotes), designNotesStub(""), 1)
	}

	// Refuse a body GitHub would reject, before any network call: the size is
	// known locally, and GitHub's own error names no change and no remedy.
	if len(body) > GitHubBodyLimit {
		return Ref{}, oversizedBodyError(item.Slug, body)
	}

	labels := slices.Clone(desiredLabels(item))

	// Defend against duplicates: if we have no cached ref, look one up by
	// marker, retrying briefly in case a very-recently-created issue (by
	// another cache-less run, e.g. a prior CI run for the same push burst)
	// hasn't reached GitHub's search index yet.
	if existing == nil {
		found, err := findWithRetry(ctx, func(ctx context.Context) (*Ref, error) { return p.Find(ctx, item.Slug) })
		if err != nil {
			return Ref{}, err
		}
		if found != nil {
			found.Adopted = true
		}
		existing = found
	}

	// A new item of a kind gets its type when the repo offers it, else its
	// kind label under the -labels opt-in.
	var itemType, kindLabel string
	if existing == nil && item.Kind != "" {
		itemType, kindLabel = p.ClassifyKind(ctx, item.Kind, item.ManagedLabels)
		if kindLabel != "" && !slices.Contains(labels, kindLabel) {
			labels = append(labels, kindLabel)
		}
	}

	// KeepLabels: an existing issue's labels are left exactly as they are, and
	// its repo's label definitions are not touched either.
	if existing == nil || !item.KeepLabels {
		if err := p.EnsureLabels(ctx, labels); err != nil {
			return Ref{}, err
		}
	}

	if existing == nil {
		args := append([]string{"issue", "create"}, p.repoFlag()...)
		args = append(args, "--title", item.Title, "--body", body)
		for _, l := range labels {
			args = append(args, "--label", l)
		}
		url, err := p.run(ctx, args...)
		if err != nil {
			return Ref{}, err
		}
		ref := Ref{Provider: p.Name(), ID: numberFromURL(url), URL: url, KindLabel: kindLabel}
		if itemType != "" {
			fallback := ""
			if item.ManagedLabels {
				fallback = p.Kinds.LabelFor(item.Kind)
			}
			ref.ItemType, ref.KindLabel = p.setIssueType(ctx, ref.ID, itemType, fallback)
		}
		if designOverflow {
			if err := p.syncDesignComment(ctx, ref.ID, item, &body); err != nil {
				return Ref{}, err
			}
			editArgs := append([]string{"issue", "edit", ref.ID}, p.repoFlag()...)
			editArgs = append(editArgs, "--body", body)
			if _, err := p.run(ctx, editArgs...); err != nil {
				return Ref{}, err
			}
		}
		if item.Closed {
			ref.BaseClosed = boolPtr(true)
			return ref, p.close(ctx, ref.ID, item)
		}
		if item.ManageClosed {
			ref.BaseClosed = boolPtr(false)
		}
		return ref, nil
	}

	num := existing.ID

	// Look up label/state before touching anything else, so the closed-issue
	// guard below runs ahead of every write (title, body, labels, design
	// comment) rather than just the last one.
	add, remove, currentlyClosed, err := p.labelDelta(ctx, num, labels, func(name string) bool { return reconciledLabel(item, name) })
	if err != nil {
		return Ref{}, err
	}
	if item.KeepLabels {
		add, remove = nil, nil
	}

	// Refuse to write to a closed issue without -force — but only when this
	// push has no explicit opinion about open/closed state at all
	// (!ManageClosed). A plain content/task sync has no reason to touch a
	// closed issue, so a closed state there is the strongest available
	// signal that the ref is stale: this is what let a sync go on writing to
	// api's closed duplicate #3692 and report success while updating
	// something nobody reads. When ManageClosed is true, the three-way merge
	// below already decides reopen-vs-defer deliberately and safely; gating
	// that on -force too would just make -close-completed unusable.
	if currentlyClosed && !item.ManageClosed && !item.Force {
		return Ref{}, &ClosedIssueError{Slug: item.Slug, ID: num, URL: existing.URL}
	}

	if designOverflow {
		if err := p.syncDesignComment(ctx, num, item, &body); err != nil {
			return Ref{}, err
		}
	} else if strings.TrimSpace(item.DesignNotes) != "" {
		// Fits inline again; mark any leftover overflow comment stale.
		if err := p.markDesignCommentStale(ctx, num, item.Slug); err != nil {
			return Ref{}, err
		}
	}
	args := append([]string{"issue", "edit", num}, p.repoFlag()...)
	args = append(args, "--title", item.Title, "--body", body)
	for _, l := range add {
		args = append(args, "--add-label", l)
	}
	for _, l := range remove {
		args = append(args, "--remove-label", l)
	}
	if _, err := p.run(ctx, args...); err != nil {
		return Ref{}, err
	}
	ref := *existing
	if !item.ManageClosed {
		return ref, nil
	}
	switch {
	case item.Closed && !currentlyClosed:
		ref.BaseClosed = boolPtr(true)
		return ref, p.close(ctx, num, item)

	case item.Closed && currentlyClosed && (item.CloseComment != "" || (item.CloseReason != "" && item.CloseReason != CloseReasonCompleted)):
		return ref, fmt.Errorf("issue #%s is already closed, so the close reason and comment cannot be recorded; reopen it (gh issue reopen %s) and archive again", num, num)

	case !item.Closed && currentlyClosed:
		// Three-way merge on open/closed state, mirroring the board's human-move
		// detection. specsync may only undo a close it made itself: with a base of
		// true, "closed" is specsync's own last assertion and local work has since
		// reappeared, which is what reopen is for. With a base of false or nil the
		// close came from outside — a merged PR, a human, a reviewing agent — and
		// specsync is glue, not a second authority on it. Reopening there is the
		// clobber: it would undo a deliberate close on the next unrelated spec push.
		//
		// Note the asymmetry: an external close is never adopted as the new base, so
		// specsync stays deferential from then on rather than re-arming itself to
		// reopen later. Whoever took over the state keeps it until specsync closes
		// the item again on its own.
		if existing.BaseClosed == nil || !*existing.BaseClosed {
			reason := "never asserted"
			if existing.BaseClosed != nil && !*existing.BaseClosed {
				reason = "externally closed"
			}
			ref.ClosedDeferred = reason
			return ref, nil
		}
		ref.BaseClosed = boolPtr(false)
		return ref, p.reopen(ctx, num)

	default:
		// Remote already matches the desired state; record it as the base so a
		// later divergence is measured against something.
		ref.BaseClosed = boolPtr(item.Closed)
		return ref, nil
	}
}

func boolPtr(b bool) *bool { return &b }

// AmbiguousMarkerError reports that marker search matched more than one
// issue for a change's slug. This is the exact shape of the observed
// api failure: a hand-added marker raced GitHub's search index, a sync
// found nothing and created a duplicate, and a *later* sync's marker search
// then had two candidates to choose between — silently taking the first was
// how it kept writing to the wrong one. Find refuses to pick; the caller
// (sync) surfaces this error instead of pushing, and points at `adopt` to
// bind the right issue explicitly.
type AmbiguousMarkerError struct {
	Slug       string
	Candidates []Ref // every issue whose body carries the marker, for display
}

// AllClosed reports whether the marker search read every candidate as closed.
// A candidate whose state was not read counts as open, so an unknown state
// never relaxes the guard.
func (e *AmbiguousMarkerError) AllClosed() bool {
	if len(e.Candidates) == 0 {
		return false
	}
	for _, c := range e.Candidates {
		if !c.RemoteClosed {
			return false
		}
	}
	return true
}

func (e *AmbiguousMarkerError) Error() string {
	urls := make([]string, len(e.Candidates))
	for i, c := range e.Candidates {
		urls[i] = c.URL
	}
	return fmt.Sprintf("ambiguous marker: %d issues carry the marker for %q (%s) — run `specsync adopt -change %s -issue <n>` to bind the right one",
		len(e.Candidates), e.Slug, strings.Join(urls, ", "), e.Slug)
}

// ClosedIssueError reports refusal to write to a closed issue without
// -force. See AmbiguousMarkerError for the sibling guard on marker search;
// both exist because a stale ref can point at an issue that no longer
// represents the change, and writing to it anyway is how a sync used to
// report success while updating something nobody reads.
type ClosedIssueError struct {
	Slug string
	ID   string
	URL  string
}

func (e *ClosedIssueError) Error() string {
	return fmt.Sprintf("issue %s is closed; refusing to write to it (stale ref?) — pass -force to override, or run `specsync adopt -change %s -issue %s` if this is genuinely the right issue",
		e.URL, e.Slug, e.ID)
}

func (p *GitHubProvider) Find(ctx context.Context, slug string) (*Ref, error) {
	matches, err := p.findBySearch(ctx, slug)
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 && sliceMarkerSlug.MatchString(slug) {
		if matches, err = p.findLegacySlice(ctx, slug); err != nil {
			return nil, err
		}
	}
	return oneMatch(slug, matches)
}

// FindSlice finds a slice child issue under its known parent: the marker
// search, then the parent's native sub-issues (a child the search index does
// not show yet), then the legacy type:slice listing. A parent without a GitHub
// issue URL skips the sub-issue step. A failed sub-issue read is an error, not
// a miss, so a run cannot create a second child.
func (p *GitHubProvider) FindSlice(ctx context.Context, parent Ref, slug string) (*Ref, error) {
	matches, err := p.findBySearch(ctx, slug)
	if err != nil {
		return nil, err
	}
	if _, _, _, perr := parseIssueURL(parent.URL); len(matches) == 0 && perr == nil {
		if matches, err = p.subIssueMarkers(ctx, parent, slug); err != nil {
			return nil, fmt.Errorf("read sub-issues of %s: %w", parent.URL, err)
		}
	}
	if len(matches) == 0 {
		if matches, err = p.findLegacySlice(ctx, slug); err != nil {
			return nil, err
		}
	}
	return oneMatch(slug, matches)
}

func oneMatch(slug string, matches []Ref) (*Ref, error) {
	switch len(matches) {
	case 0:
		return nil, nil
	case 1:
		return &matches[0], nil
	default:
		return nil, &AmbiguousMarkerError{Slug: slug, Candidates: matches}
	}
}

// findBySearch finds the issues carrying slug's marker through the search index.
func (p *GitHubProvider) findBySearch(ctx context.Context, slug string) ([]Ref, error) {
	// Search the inner token (not the full HTML comment) for friendlier indexing.
	// A slug with a colon (an epic or a slice) is quoted: unquoted, GitHub reads
	// the colon as a qualifier.
	search := fmt.Sprintf("specsync:change=%s in:body", slug)
	if strings.Contains(slug, ":") {
		search = fmt.Sprintf("\"specsync:change=%s\" in:body", slug)
	}
	args := append([]string{"issue", "list"}, p.repoFlag()...)
	args = append(args, "--state", "all", "--search", search, "--json", "number,url,body,state", "--limit", "30")
	return p.findMarker(ctx, args, slug)
}

// findLegacySlice lists type:slice issues, for slices created while the label
// was always added.
func (p *GitHubProvider) findLegacySlice(ctx context.Context, slug string) ([]Ref, error) {
	args := append([]string{"issue", "list"}, p.repoFlag()...)
	args = append(args, "--state", "all", "--label", "type:slice", "--json", "number,url,body,state", "--limit", "200")
	return p.findMarker(ctx, args, slug)
}

// subIssueMarkers returns the sub-issues of an issue whose body carries slug's
// identity marker.
func (p *GitHubProvider) subIssueMarkers(ctx context.Context, parent Ref, slug string) ([]Ref, error) {
	subs, _, err := p.SubIssues(ctx, parent)
	if IsMissingField(err) {
		return nil, nil // no sub-issues on this server: the other lookups remain
	}
	if err != nil {
		return nil, err
	}
	want := marker(slug)
	var matches []Ref
	for _, s := range subs {
		if strings.Contains(s.Body, want) {
			matches = append(matches, s.Ref)
		}
	}
	return matches, nil
}

// SubIssue is one native sub-issue of an issue.
type SubIssue struct {
	Ref   Ref
	Title string
	State string // lower case: open or closed
	Body  string
}

// SubIssues lists parent's native sub-issues, every page of them, in whatever
// repositories they live. GitHub leaves out (or nulls) a sub-issue the token
// cannot read and says why beside the rest: those reasons come back as notes
// and the readable sub-issues are still returned. err is set only when no
// page could be read.
func (p *GitHubProvider) SubIssues(ctx context.Context, parent Ref) ([]SubIssue, []string, error) {
	owner, repo, number, err := parseIssueURL(parent.URL)
	if err != nil {
		return nil, nil, err
	}
	query := `
		query($owner: String!, $repo: String!, $number: Int!, $after: String) {
			repository(owner: $owner, name: $repo) {
				issue(number: $number) {
					subIssues(first: 100, after: $after) {
						pageInfo {
							hasNextPage
							endCursor
						}
						nodes {
							number
							url
							title
							state
							body
							repository {
								nameWithOwner
							}
						}
					}
				}
			}
		}
	`
	var subs []SubIssue
	var notes []string
	skipped := 0
	after := ""
	for {
		var out struct {
			Repository struct {
				Issue *struct {
					SubIssues struct {
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []*struct {
							Number     int    `json:"number"`
							URL        string `json:"url"`
							Title      string `json:"title"`
							State      string `json:"state"`
							Body       string `json:"body"`
							Repository struct {
								NameWithOwner string `json:"nameWithOwner"`
							} `json:"repository"`
						} `json:"nodes"`
					} `json:"subIssues"`
				} `json:"issue"`
			} `json:"repository"`
		}
		vars := []string{"-f", "owner=" + owner, "-f", "repo=" + repo, "-F", fmt.Sprintf("number=%d", number)}
		if after != "" {
			vars = append(vars, "-f", "after="+after)
		}
		partial, err := p.graphqlPartial(ctx, "readSubIssues", query, &out, vars...)
		if err != nil && after != "" {
			notes = append(notes, fmt.Sprintf("sub-issues of %s after the first %d could not be read: %s", parent.URL, len(subs)+skipped, errReason(err)))
			break
		}
		if err != nil {
			return nil, nil, err
		}
		notes = append(notes, partial...)
		if out.Repository.Issue == nil {
			if len(partial) == 0 {
				return nil, nil, fmt.Errorf("readSubIssues: %s not found", parent.URL)
			}
			return nil, nil, fmt.Errorf("readSubIssues: %s", strings.Join(partial, "; "))
		}
		page := out.Repository.Issue.SubIssues
		for _, n := range page.Nodes {
			if n == nil || n.Number == 0 || n.URL == "" {
				skipped++
				continue
			}
			provider := p.Name()
			if nwo := n.Repository.NameWithOwner; nwo != "" && !strings.EqualFold("github:"+nwo, provider) {
				provider = "github:" + nwo
			}
			subs = append(subs, SubIssue{
				Ref:   Ref{Provider: provider, ID: fmt.Sprintf("%d", n.Number), URL: n.URL},
				Title: n.Title,
				State: strings.ToLower(n.State),
				Body:  n.Body,
			})
		}
		if !page.PageInfo.HasNextPage || page.PageInfo.EndCursor == "" || page.PageInfo.EndCursor == after {
			break
		}
		after = page.PageInfo.EndCursor
	}
	if skipped > 0 {
		notes = append(notes, fmt.Sprintf("%d sub-issue(s) of %s could not be read", skipped, parent.URL))
	}
	return subs, notes, nil
}

// listLimit is the --limit an issue listing was asked for, or 30 (gh's default).
func listLimit(args []string) int {
	for i, a := range args {
		if a == "--limit" && i+1 < len(args) {
			if n, err := strconv.Atoi(args[i+1]); err == nil {
				return n
			}
		}
	}
	return 30
}

// findMarker runs an issue listing and keeps the issues whose body carries
// slug's identity marker; the search index is a hint, the marker is the proof.
func (p *GitHubProvider) findMarker(ctx context.Context, args []string, slug string) ([]Ref, error) {
	out, err := p.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	if out == "" || out == "[]" {
		return nil, nil
	}
	var items []struct {
		Number int    `json:"number"`
		URL    string `json:"url"`
		Body   string `json:"body"`
		State  string `json:"state"`
	}
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		return nil, fmt.Errorf("parse gh issue list: %w", err)
	}
	want := marker(slug)
	// A full page may hide more matches, an open one among them: then no state
	// counts as read, so AllClosed cannot relax the ambiguity guard.
	full := len(items) >= listLimit(args)
	var matches []Ref
	for _, it := range items {
		if strings.Contains(it.Body, want) {
			matches = append(matches, Ref{Provider: p.Name(), ID: fmt.Sprintf("%d", it.Number), URL: it.URL,
				RemoteClosed: !full && strings.EqualFold(it.State, "closed")})
		}
	}
	return matches, nil
}

// SearchOpenIssues finds open issues matching a free-text query, satisfying the
// IssueSearcher capability used by `scan`.
func (p *GitHubProvider) SearchOpenIssues(ctx context.Context, query string) ([]FetchedItem, error) {
	args := append([]string{"issue", "list"}, p.repoFlag()...)
	args = append(args, "--state", "open", "--search", query, "--json", "number,title,url,body", "--limit", "50")
	out, err := p.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	if out == "" || out == "[]" {
		return nil, nil
	}
	var items []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		URL    string `json:"url"`
		Body   string `json:"body"`
	}
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		return nil, fmt.Errorf("parse gh issue list: %w", err)
	}
	var out2 []FetchedItem
	for _, it := range items {
		out2 = append(out2, FetchedItem{
			ID:    fmt.Sprintf("%d", it.Number),
			Title: it.Title,
			URL:   it.URL,
			Body:  it.Body,
		})
	}
	return out2, nil
}

// ListOpenPRs returns open pull requests from the target repo.
func (p *GitHubProvider) ListOpenPRs(ctx context.Context) ([]PRState, error) {
	args := append([]string{"pr", "list"}, p.repoFlag()...)
	args = append(args, "--state", "open", "--json", "number,url,title,headRefName,body")
	out, err := p.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	if out == "" || out == "[]" {
		return nil, nil
	}
	var items []PRState
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		return nil, fmt.Errorf("parse gh pr list: %w", err)
	}
	return items, nil
}

// ListRecentMergedPRs returns recently merged pull requests from the target repo.
func (p *GitHubProvider) ListRecentMergedPRs(ctx context.Context) ([]PRState, error) {
	args := append([]string{"pr", "list"}, p.repoFlag()...)
	args = append(args, "--state", "merged", "--limit", "50", "--json", "number,url,title,headRefName,body")
	out, err := p.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	if out == "" || out == "[]" {
		return nil, nil
	}
	var items []PRState
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		return nil, fmt.Errorf("parse gh pr list: %w", err)
	}
	for i := range items {
		items[i].Merged = true
	}
	return items, nil
}

// SupportsCloseReason reports that GitHub closes with a reason.
func (p *GitHubProvider) SupportsCloseReason() bool { return true }

// close closes the issue with the item's reason and optional comment in one
// call, so a failure posts nothing and a retry cannot duplicate the comment.
func (p *GitHubProvider) close(ctx context.Context, num string, item WorkItem) error {
	args := append([]string{"issue", "close", num}, p.repoFlag()...)
	if item.CloseComment != "" {
		args = append(args, "--comment", item.CloseComment)
	}
	switch item.CloseReason {
	case CloseReasonNotPlanned:
		args = append(args, "--reason", "not planned")
	case CloseReasonDuplicate:
		args = append(args, "--reason", "duplicate", "--duplicate-of", item.DuplicateOf)
	}
	_, err := p.run(ctx, args...)
	return err
}

func (p *GitHubProvider) reopen(ctx context.Context, num string) error {
	args := append([]string{"issue", "reopen", num}, p.repoFlag()...)
	_, err := p.run(ctx, args...)
	return err
}

// EnsureLabels makes every desired label exist. --force is idempotent: it
// creates the label or updates it if present.
func (p *GitHubProvider) EnsureLabels(ctx context.Context, labels []string) error {
	for _, l := range labels {
		args := append([]string{"label", "create", l, "--force"}, p.repoFlag()...)
		if _, err := p.run(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

// labelDelta computes which labels to add, and which labels reconciled accepts
// to remove, so the issue ends up with the desired set. Others are left alone.
func (p *GitHubProvider) labelDelta(ctx context.Context, num string, desired []string, reconciled func(string) bool) (add, remove []string, closed bool, err error) {
	args := append([]string{"issue", "view", num}, p.repoFlag()...)
	args = append(args, "--json", "labels,state")
	out, err := p.run(ctx, args...)
	if err != nil {
		return nil, nil, false, err
	}
	var v struct {
		State  string `json:"state"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return nil, nil, false, fmt.Errorf("parse labels: %w", err)
	}
	current := map[string]bool{}
	for _, l := range v.Labels {
		current[l.Name] = true
	}
	want := map[string]bool{}
	for _, l := range desired {
		want[l] = true
		if !current[l] {
			add = append(add, l)
		}
	}
	for name := range current {
		if !want[name] && reconciled(name) {
			remove = append(remove, name)
		}
	}
	return add, remove, strings.EqualFold(v.State, "closed"), nil
}

// ApplyLabelDelta adds and removes labels on an existing issue using gh CLI.
func (p *GitHubProvider) ApplyLabelDelta(ctx context.Context, num string, add, remove []string) error {
	for _, l := range remove {
		args := append([]string{"issue", "edit", num}, p.repoFlag()...)
		args = append(args, "--remove-label", l)
		if _, err := p.run(ctx, args...); err != nil {
			return fmt.Errorf("remove label %s: %w", l, err)
		}
	}
	for _, l := range add {
		args := append([]string{"issue", "edit", num}, p.repoFlag()...)
		args = append(args, "--add-label", l)
		if _, err := p.run(ctx, args...); err != nil {
			return fmt.Errorf("add label %s: %w", l, err)
		}
	}
	return nil
}

// desiredLabels returns the labels an issue should end up with after a push.
func desiredLabels(item WorkItem) []string {
	if item.Labels != nil {
		return item.Labels
	}
	var labels []string
	if item.ManagedLabels {
		labels = append(labels, "specsync", "stage:"+string(item.Stage))
	}
	if item.Priority > 0 {
		labels = append(labels, fmt.Sprintf("priority:%d", item.Priority))
	}
	return labels
}

// managedLabel reports whether a label is owned by specsync and therefore safe
// to reconcile (add/remove) on updates.
func managedLabel(name string) bool {
	return name == "specsync" ||
		strings.HasPrefix(name, "stage:") ||
		strings.HasPrefix(name, "priority:")
}

// reconciledLabel reports whether a push may remove name from an existing
// issue. Without the -labels opt-in only priority:* is reconciled, and only
// when the change sets a priority; specsync and stage:* are left alone.
func reconciledLabel(item WorkItem, name string) bool {
	if item.Labels != nil {
		return managedLabel(name)
	}
	if strings.HasPrefix(name, "priority:") {
		return item.Priority > 0
	}
	return item.ManagedLabels && managedLabel(name)
}

func numberFromURL(url string) string {
	if i := strings.LastIndex(url, "/"); i >= 0 {
		return url[i+1:]
	}
	return url
}

// ReferenceLine returns the PR-body reference line for the change's tracker item.
// When allTasksComplete is true the line upgrades to "Closes #N"; otherwise it
// stays "Part of #N". The number comes from ref.ID (the issue/PR number).
func (p *GitHubProvider) ReferenceLine(ref Ref, allTasksComplete bool) string {
	if ref.ID == "" {
		return ""
	}
	if allTasksComplete {
		return fmt.Sprintf("Closes #%s", ref.ID)
	}
	return fmt.Sprintf("Part of #%s", ref.ID)
}

// ReadDependencies queries GitHub for the blockedBy and blocking edges on the
// issue identified by ref, from Issue.blockedBy and Issue.blocking (the
// issueDependenciesSummary fields of the same names are only counts). This is
// the source of truth for dependency reconciliation on GitHub.
func (p *GitHubProvider) ReadDependencies(ctx context.Context, ref Ref) ([]DependencyEdge, error) {
	owner, repo, number, err := parseIssueURL(ref.URL)
	if err != nil {
		return nil, err
	}

	query := `
		query($owner: String!, $repo: String!, $number: Int!) {
			repository(owner: $owner, name: $repo) {
				issue(number: $number) {
					blockedBy(first: 100) {
						edges {
							node {
								id
								url
							}
						}
					}
					blocking(first: 100) {
						edges {
							node {
								id
								url
							}
						}
					}
				}
			}
		}
	`

	type issueEdges struct {
		Edges []struct {
			Node struct {
				ID  string `json:"id"`
				URL string `json:"url"`
			} `json:"node"`
		} `json:"edges"`
	}
	var out struct {
		Repository struct {
			Issue struct {
				BlockedBy issueEdges `json:"blockedBy"`
				Blocking  issueEdges `json:"blocking"`
			} `json:"issue"`
		} `json:"repository"`
	}

	if err := p.graphql(ctx, "readDependencies", query, &out,
		"-f", "owner="+owner,
		"-f", "repo="+repo,
		"-F", "number="+fmt.Sprintf("%d", number),
	); err != nil {
		return nil, err
	}

	var edges []DependencyEdge
	for _, e := range out.Repository.Issue.BlockedBy.Edges {
		r := *refFromURL(e.Node.URL)
		edges = append(edges, DependencyEdge{
			Ref:    r,
			NodeID: e.Node.ID,
		})
	}
	for _, e := range out.Repository.Issue.Blocking.Edges {
		r := *refFromURL(e.Node.URL)
		edges = append(edges, DependencyEdge{
			Ref:      r,
			NodeID:   e.Node.ID,
			IsBlocks: true,
		})
	}
	return edges, nil
}

// ReadDependenciesForRef reads the blockedBy edges for a specific ref
// (used to check the inverse edge for "## Blocks").
func (p *GitHubProvider) ReadDependenciesForRef(ctx context.Context, ref Ref) ([]DependencyEdge, error) {
	edges, err := p.ReadDependencies(ctx, ref)
	if err != nil {
		return nil, err
	}
	// Only return blockedBy edges (not blocks).
	var blockedBy []DependencyEdge
	for _, e := range edges {
		if !e.IsBlocks {
			blockedBy = append(blockedBy, e)
		}
	}
	return blockedBy, nil
}

// ResolveNodeID returns the GitHub node id for the issue at url.
// The node id is required for addBlockedBy / removeBlockedBy mutations.
func (p *GitHubProvider) ResolveNodeID(ctx context.Context, url string) (string, error) {
	owner, repo, number, err := parseIssueURL(url)
	if err != nil {
		return "", err
	}

	query := `
		query($owner: String!, $repo: String!, $number: Int!) {
			repository(owner: $owner, name: $repo) {
				issue(number: $number) {
					id
				}
			}
		}
	`

	var out struct {
		Repository struct {
			Issue struct {
				ID string `json:"id"`
			} `json:"issue"`
		} `json:"repository"`
	}

	if err := p.graphql(ctx, "resolveNodeID", query, &out,
		"-f", "owner="+owner,
		"-f", "repo="+repo,
		"-F", "number="+fmt.Sprintf("%d", number),
	); err != nil {
		return "", err
	}
	return out.Repository.Issue.ID, nil
}

// AddBlockedBy records that the issue with node id issueNodeID is blocked by
// the issue with node id blockingNodeID. Both are GraphQL node ids, not
// issue numbers.
func (p *GitHubProvider) AddBlockedBy(ctx context.Context, issueNodeID, blockingNodeID string) error {
	mutation := `
		mutation($issueId: ID!, $blockingIssueId: ID!) {
			addBlockedBy(input: {issueId: $issueId, blockingIssueId: $blockingIssueId}) {
				clientMutationId
			}
		}
	`
	return p.graphql(ctx, "addBlockedBy", mutation, nil,
		"-f", "issueId="+issueNodeID,
		"-f", "blockingIssueId="+blockingNodeID,
	)
}

// RemoveBlockedBy removes the edge that blocks the issue with node id
// issueNodeID on the issue with node id blockingNodeID.
func (p *GitHubProvider) RemoveBlockedBy(ctx context.Context, issueNodeID, blockingNodeID string) error {
	mutation := `
		mutation($issueId: ID!, $blockingIssueId: ID!) {
			removeBlockedBy(input: {issueId: $issueId, blockingIssueId: $blockingIssueId}) {
				clientMutationId
			}
		}
	`
	return p.graphql(ctx, "removeBlockedBy", mutation, nil,
		"-f", "issueId="+issueNodeID,
		"-f", "blockingIssueId="+blockingNodeID,
	)
}

// LinkSubIssue nests child under parent as a native GitHub sub-issue.
func (p *GitHubProvider) LinkSubIssue(ctx context.Context, parent, child Ref) error {
	parentID, err := p.ResolveNodeID(ctx, parent.URL)
	if err != nil {
		return err
	}
	childID, err := p.ResolveNodeID(ctx, child.URL)
	if err != nil {
		return err
	}
	mutation := `
		mutation($issueId: ID!, $subIssueId: ID!) {
			addSubIssue(input: {issueId: $issueId, subIssueId: $subIssueId}) {
				clientMutationId
			}
		}
	`
	err = p.graphql(ctx, "addSubIssue", mutation, nil, "-f", "issueId="+parentID, "-f", "subIssueId="+childID)
	if err != nil && nestRefusal(err) {
		return fmt.Errorf("%w: %v", ErrNestRefused, err)
	}
	return err
}

// nestRefusal reports whether an addSubIssue error is GitHub refusing the
// nesting itself (a limit, a cross-repository or cross-organization rule, an
// existing parent) rather than a transient failure (rate limit, network,
// access), which a later run should retry.
func nestRefusal(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, transient := range []string{"rate limit", "timeout", "timed out", "connection", "network", "could not resolve",
		"not found", "forbidden", "permission", "not accessible", "unauthorized", "bad credentials", "http 5"} {
		if strings.Contains(msg, transient) {
			return false
		}
	}
	for _, refusal := range []string{"parent", "duplicate", "more than", "limit", "maximum", "cross", "different owner",
		"different organization", "not supported", "not allowed", "cannot be added", "can not be added"} {
		if strings.Contains(msg, refusal) {
			return true
		}
	}
	return false
}

// AddBlockedByRef records that issue is blocked by blocker.
func (p *GitHubProvider) AddBlockedByRef(ctx context.Context, issue, blocker Ref) error {
	issueID, err := p.ResolveNodeID(ctx, issue.URL)
	if err != nil {
		return err
	}
	blockerID, err := p.ResolveNodeID(ctx, blocker.URL)
	if err != nil {
		return err
	}
	return p.AddBlockedBy(ctx, issueID, blockerID)
}

// IsSubIssue reports whether child is already nested under parent.
func (p *GitHubProvider) IsSubIssue(ctx context.Context, parent, child Ref) (bool, error) {
	got, err := p.ParentIssue(ctx, child)
	return sameIssueURL(got, parent.URL), err
}

// ParentIssue returns the URL of child's parent issue, or "" when it has none.
func (p *GitHubProvider) ParentIssue(ctx context.Context, child Ref) (string, error) {
	owner, repo, number, err := parseIssueURL(child.URL)
	if err != nil {
		return "", err
	}
	query := `
		query($owner: String!, $repo: String!, $number: Int!) {
			repository(owner: $owner, name: $repo) {
				issue(number: $number) {
					parent {
						url
					}
				}
			}
		}
	`
	var out struct {
		Repository struct {
			Issue struct {
				Parent *struct {
					URL string `json:"url"`
				} `json:"parent"`
			} `json:"issue"`
		} `json:"repository"`
	}
	if err := p.graphql(ctx, "readParent", query, &out,
		"-f", "owner="+owner, "-f", "repo="+repo, "-F", fmt.Sprintf("number=%d", number)); err != nil {
		return "", err
	}
	if out.Repository.Issue.Parent == nil {
		return "", nil
	}
	return out.Repository.Issue.Parent.URL, nil
}

// parentsOf reads the parent issue URL of several issues of repo (owner/name)
// in one query, keyed by issue number; an issue without a parent, or one
// GitHub could not return, is missing from the map.
func (p *GitHubProvider) parentsOf(ctx context.Context, repo string, numbers []string) (map[string]string, error) {
	got, _, err := p.issuesByNumber(ctx, repo, numbers, "parent { url }")
	if err != nil {
		return nil, err
	}
	parents := map[string]string{}
	for n, raw := range got {
		var v struct {
			Parent *struct {
				URL string `json:"url"`
			} `json:"parent"`
		}
		if json.Unmarshal(raw, &v) == nil && v.Parent != nil {
			parents[n] = v.Parent.URL
		}
	}
	return parents, nil
}

// issuesByNumber reads fields (a GraphQL selection) of several issues of repo
// (owner/name) with one aliased query per hundred, keyed by issue number. An
// issue GitHub could not return (deleted, transferred, no access) is missing
// from the map and its error is among the returned messages; err is set only
// when a query failed as a whole.
func (p *GitHubProvider) issuesByNumber(ctx context.Context, repo string, numbers []string, fields string) (map[string]json.RawMessage, []string, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return nil, nil, fmt.Errorf("repository %q is not owner/name", repo)
	}
	got := map[string]json.RawMessage{}
	var msgs []string
	for len(numbers) > 0 {
		chunk := numbers[:min(100, len(numbers))]
		numbers = numbers[len(chunk):]
		var b strings.Builder
		for _, n := range chunk {
			if num, err := strconv.Atoi(n); err == nil && num > 0 {
				fmt.Fprintf(&b, "i%d: issue(number: %d) { %s }\n", num, num, fields)
			}
		}
		if b.Len() == 0 {
			continue
		}
		query := "query($owner: String!, $repo: String!) {\nrepository(owner: $owner, name: $repo) {\n" + b.String() + "}\n}"
		var out struct {
			Repository map[string]json.RawMessage `json:"repository"`
		}
		partial, err := p.graphqlPartial(ctx, "readIssues", query, &out, "-f", "owner="+owner, "-f", "repo="+name)
		if err != nil {
			return nil, nil, err
		}
		msgs = append(msgs, partial...)
		for _, n := range chunk {
			num, _ := strconv.Atoi(n)
			if v, ok := out.Repository["i"+strconv.Itoa(num)]; ok && string(v) != "null" {
				got[n] = v
			}
		}
	}
	return got, msgs, nil
}

// IsMissingField reports whether err is GitHub rejecting a query because its
// schema lacks a field (an older GitHub Enterprise without sub-issues, say):
// the feature is absent, not the server down.
func IsMissingField(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "doesn't exist on type") || strings.Contains(msg, "does not exist on type")
}

// graphqlPartial runs a query whose answer may be partial: GitHub returns the
// data it could read beside an error for each part it could not. It decodes
// the data into out and returns those errors' messages; err is set only when
// there is no data at all.
func (p *GitHubProvider) graphqlPartial(ctx context.Context, op, query string, out any, vars ...string) ([]string, error) {
	args := append([]string{"api", "graphql", "-f", "query=" + query}, vars...)
	raw, runErr := p.run(ctx, args...)
	if runErr != nil {
		var ghErr *GHError
		if !errors.As(runErr, &ghErr) || !strings.HasPrefix(strings.TrimSpace(ghErr.Stdout), "{") {
			return nil, classifyBoardError(op, runErr)
		}
		raw = ghErr.Stdout
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		if runErr != nil {
			return nil, classifyBoardError(op, runErr)
		}
		return nil, fmt.Errorf("%s: parse graphql response: %w", op, err)
	}
	var msgs []string
	for _, e := range env.Errors {
		msgs = append(msgs, e.Message)
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		if len(msgs) == 0 && runErr != nil {
			return nil, classifyBoardError(op, runErr)
		}
		if len(msgs) == 0 {
			msgs = []string{"no data"}
		}
		return nil, fmt.Errorf("%s: %s", op, strings.Join(msgs, "; "))
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return nil, fmt.Errorf("%s: decode graphql data: %w", op, err)
	}
	return msgs, nil
}

// BlockedByRefs lists the issues that block issue.
func (p *GitHubProvider) BlockedByRefs(ctx context.Context, issue Ref) ([]Ref, error) {
	edges, err := p.ReadDependenciesForRef(ctx, issue)
	if err != nil {
		return nil, err
	}
	refs := make([]Ref, 0, len(edges))
	for _, e := range edges {
		refs = append(refs, e.Ref)
	}
	return refs, nil
}

// OpenIssues lists the open issues in the target repo (capped).
func (p *GitHubProvider) OpenIssues(ctx context.Context) ([]OpenIssue, error) {
	args := append([]string{"issue", "list"}, p.repoFlag()...)
	args = append(args, "--state", "open", "--json", "number,title,url", "--limit", "200")
	out, err := p.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var issues []OpenIssue
	if err := json.Unmarshal([]byte(out), &issues); err != nil {
		return nil, err
	}
	return issues, nil
}
