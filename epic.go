package specsync

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// EpicOptions configures a specsync epic run: mint (or converge onto) a
// coordination epic issue and wire every child to it.
type EpicOptions struct {
	OpenSpecDir string
	Title       string
	Repo        string   // resolves bare "#N" children; unrelated to where a slug child's own issue lives
	Children    []string // raw --child arguments: local change slugs or issue references

	// DryRun must mirror the CLI's --dry-run: it is threaded into the Sync
	// call made for an unsynced slug child so that path never persists a ref
	// to disk on a dry run, exactly like every other dry-run path in this
	// codebase. It does not affect EpicProvider/ChildProviderFor directly —
	// the caller is responsible for substituting dry-run (fake-gh) providers
	// there, the same way runSync/runArchive do.
	DryRun bool

	// Labels is the -labels opt-in: a new epic gets its specsync label (and
	// type:epic, when the repo has no Epic type) only when it is set, and an
	// unsynced slug child is synced with it. An existing epic's labels are
	// left as they are either way.
	Labels bool

	// Kinds names the epic's kind label for a provider without issue types
	// (zero = defaults); a GitHub provider carries its own.
	Kinds KindConfig

	// EpicProvider projects the epic issue itself, already targeting Repo (or
	// its auto-detected default) — built by the caller the same way every
	// other subcommand builds its GitHub provider.
	EpicProvider WorkProvider

	// ChildProviderFor returns the WorkProvider for a child's repo: "" for a
	// local slug child (synced against the caller's own default/auto-detected
	// repo), or "owner/name" for a cross-repo issue reference. May be called
	// more than once for the same repo; callers that shell out to resolve a
	// provider may want to cache by repo themselves.
	ChildProviderFor func(repo string) WorkProvider
}

// EpicChildResult describes one child after being wired to the epic.
type EpicChildResult struct {
	Arg    string // the raw --child argument, for reporting
	Kind   string // "slug" or "issue"
	Slug   string // set for slug children
	Repo   string // "owner/name", resolved
	Ref    Ref
	Synced bool // true if a slug child had no ref yet and was synced by this run

	// SubIssue is "attached", "already attached" or, on a dry run, "would
	// attach" when the child is (to be) a native sub-issue of the epic; ""
	// when it is wired through a "## Related" backlink instead.
	SubIssue string
	// Fallback says why a child is linked through "## Related" (listed in
	// the epic's section, with a backlink on the child) although the provider
	// has sub-issues: the tracker refused to nest it, or it already has
	// another parent, which specsync never changes.
	Fallback string
	// CannotCheck is why a dry run could not read the child's parent: the
	// reason a real run would fail on it. It is never "would attach".
	CannotCheck string
}

// EpicResult reports what an epic run did.
type EpicResult struct {
	Ref      Ref
	Created  bool
	Children []EpicChildResult

	// Labels are the labels a new epic is (or, on a dry run, would be)
	// created with. An existing epic's labels are left as they are.
	Labels []string

	// Type is the issue type a new epic was (or, on a dry run, would be)
	// given; "" when the repo does not offer the mapped type or refused it.
	Type string
}

// Summary counts what a run checked, for the dry-run report.
func (r *EpicResult) Summary() string {
	var attachable, attached, related, cannot int
	for _, c := range r.Children {
		switch {
		case c.CannotCheck != "":
			cannot++
		case c.SubIssue == "already attached":
			attached++
		case c.SubIssue != "":
			attachable++
		case c.Fallback != "":
			related++
		}
	}
	return fmt.Sprintf("%d attachable, %d already attached, %d related, %d cannot check", attachable, attached, related, cannot)
}

// Epic creates or converges an epic coordination issue and wires every
// child (a local change slug or an existing issue reference, possibly
// cross-repo) to it. Identity is keyed by an "epic:"-prefixed slug namespace
// derived from the normalized title, so re-running with the same title
// converges onto the same issue via the existing Push/Find/marker machinery
// (see design.md) instead of creating a duplicate.
func Epic(ctx context.Context, opts EpicOptions) (*EpicResult, error) {
	if strings.TrimSpace(opts.Title) == "" {
		return nil, fmt.Errorf("epic: title is required")
	}
	if opts.EpicProvider == nil {
		return nil, fmt.Errorf("epic: EpicProvider is required")
	}
	if opts.ChildProviderFor == nil {
		return nil, fmt.Errorf("epic: ChildProviderFor is required")
	}

	epicSlug := "epic:" + slugify(opts.Title)

	// Classify and resolve every child before touching the epic issue, so a
	// bad --child argument fails loud before any GitHub write happens.
	children := make([]EpicChildResult, 0, len(opts.Children))
	for _, arg := range opts.Children {
		e, synced, err := classifyChild(ctx, arg, opts.OpenSpecDir, opts.Repo, opts.DryRun, opts.Labels, opts.ChildProviderFor)
		if err != nil {
			return nil, fmt.Errorf("--child %q: %w", arg, err)
		}
		kind := "issue"
		if e.kind == kindSlug {
			kind = "slug"
		}
		children = append(children, EpicChildResult{
			Arg:    arg,
			Kind:   kind,
			Slug:   e.slug,
			Repo:   repoFromKey(e.ref.Provider),
			Ref:    e.ref,
			Synced: synced,
		})
	}

	childRefs := make([]Ref, 0, len(children))
	for _, c := range children {
		childRefs = append(childRefs, c.Ref)
	}

	// Mint or converge the epic issue via the unchanged Push/Find/marker
	// machinery: the "epic:"-prefixed slug namespace does the work. There is
	// no local ref cache for an epic (it has no change directory), so this
	// always resolves via Find rather than a refs.json read.
	epicRef, err := findWithRetry(ctx, func(ctx context.Context) (*Ref, error) {
		return opts.EpicProvider.Find(ctx, epicSlug)
	})
	if err != nil {
		return nil, fmt.Errorf("find existing epic: %w", err)
	}
	// An epic made before diacritics were folded carries the old slug: find it
	// by that and keep it, so a re-run converges instead of minting a second epic.
	if old := "epic:" + unfoldedSlug(opts.Title); epicRef == nil && old != epicSlug {
		epicRef, err = findWithRetry(ctx, func(ctx context.Context) (*Ref, error) {
			return opts.EpicProvider.Find(ctx, old)
		})
		if err != nil {
			return nil, fmt.Errorf("find existing epic: %w", err)
		}
		if epicRef != nil {
			epicSlug = old
		}
	}

	// A new epic gets the Epic type where the repo offers it; its kind label
	// only under the -labels opt-in and without the type. A provider with the
	// KindTyper capability decides both when it creates the epic; one without
	// it keeps the label.
	labels := []string{}
	if opts.Labels {
		labels = []string{"specsync"}
	}
	_, typed := opts.EpicProvider.(KindTyper)
	if !typed && opts.Labels {
		labels = append(labels, opts.Kinds.LabelFor(KindEpic))
	}
	// With native sub-issues the tracker shows the attached children itself,
	// so the epic's "## Related" section lists only the children that fell
	// back; without them it lists every child.
	nester, nests := opts.EpicProvider.(SubIssueNester)
	push := func(existing *Ref, related []Ref) (Ref, error) {
		ref, err := opts.EpicProvider.Push(ctx, WorkItem{
			Slug:          epicSlug,
			Title:         opts.Title,
			Body:          UpsertRelatedSection(epicBaseBody(opts.Title, nests), related),
			Labels:        labels,
			KeepLabels:    true,
			Kind:          KindEpic,
			ManagedLabels: opts.Labels,
		}, existing)
		if err != nil {
			return Ref{}, fmt.Errorf("push epic issue: %w", err)
		}
		return ref, nil
	}

	result := &EpicResult{Created: epicRef == nil, Children: children}
	var failed []string
	unchecked := 0
	// nest attaches each child to epic as a sub-issue and returns the
	// children that fall back to a "## Related" link: one that already has
	// another parent (never moved) or that the tracker refuses to nest. Any
	// other error is reported for that child and leaves it unwired, so the
	// next run retries it. A dry run only reads.
	nest := func(epic Ref) []Ref {
		var related []Ref
		for i, c := range children {
			r := &result.Children[i]
			parent, err := nester.ParentIssue(ctx, c.Ref)
			switch {
			case IsMissingField(err):
				r.Fallback = "this tracker has no sub-issues"
				related = append(related, c.Ref)
			case err != nil && opts.DryRun:
				r.CannotCheck = err.Error()
				unchecked++
			case err != nil:
				failed = append(failed, fmt.Sprintf("%s: read its parent: %v", c.Ref.URL, err))
			case sameIssueURL(parent, epic.URL):
				r.SubIssue = "already attached"
			case parent != "":
				r.Fallback = "already a sub-issue of " + parent
				related = append(related, c.Ref)
			case opts.DryRun:
				r.SubIssue = "would attach"
			default:
				err := nester.LinkSubIssue(ctx, epic, c.Ref)
				switch {
				case err == nil:
					r.SubIssue = "attached"
				case errors.Is(err, ErrNestRefused):
					r.Fallback = err.Error()
					related = append(related, c.Ref)
				default:
					failed = append(failed, fmt.Sprintf("%s: nest under %s: %v", c.Ref.URL, epic.URL, err))
				}
			}
		}
		return related
	}

	var related []Ref
	var pushedRef Ref
	switch {
	case !nests:
		related = childRefs
		pushedRef, err = push(epicRef, related)
	case epicRef != nil:
		// A child that failed for now may be listed under the epic's Related
		// from an earlier run; regenerating the body would drop it, so the
		// body is left as it is until a run wires every child.
		if related = nest(*epicRef); len(failed) == 0 {
			pushedRef, err = push(epicRef, related)
		} else {
			pushedRef = *epicRef
		}
	default:
		// A new epic has to exist before children can nest under it; the
		// fallback children, if any, are listed by a second push.
		if pushedRef, err = push(nil, nil); err == nil {
			if related = nest(pushedRef); len(related) > 0 {
				_, err = push(&pushedRef, related)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	result.Ref = pushedRef
	if result.Created {
		result.Labels = labels
		if pushedRef.KindLabel != "" && !slices.Contains(labels, pushedRef.KindLabel) {
			result.Labels = append(result.Labels, pushedRef.KindLabel)
		}
		result.Type = pushedRef.ItemType
	}

	// Every child the epic lists under "## Related" gets a backlink to it,
	// added to the child's own related links.
	for i, c := range children {
		if nests && result.Children[i].Fallback == "" {
			continue
		}
		updated, err := PushRelatedEdit(ctx, opts.ChildProviderFor(c.Repo), c.Ref, c.Slug, []Ref{pushedRef})
		if err != nil {
			return result, fmt.Errorf("wire child %s to epic: %w", c.Ref.URL, err)
		}
		result.Children[i].Ref = updated
	}
	if unchecked > 0 {
		return result, fmt.Errorf("%d child(ren) could not be checked", unchecked)
	}
	if len(failed) > 0 {
		kept := ""
		if epicRef != nil {
			kept = " (the epic's body was left as it is)"
		}
		return result, fmt.Errorf("%d child(ren) not wired to the epic%s, rerun to retry: %s", len(failed), kept, strings.Join(failed, "; "))
	}
	return result, nil
}

// classifyChild classifies one --child argument. A local change slug with no
// synced ref yet is synced first (via Sync, honoring dryRun) instead of
// erroring the way classifyArg does on its own — the automatic counterpart of
// classifyArg's "has no synced ref" error, which link.go's runLink instead
// surfaces to the user directly. providerFor("") builds the provider for the
// caller's own default/auto-detected repo: repo (the epic's own --repo) only
// governs bare "#N" resolution and is unrelated to where a local slug's own
// issue lives.
func classifyChild(ctx context.Context, arg, openspecDir, repo string, dryRun, labels bool, providerFor func(string) WorkProvider) (linkEntry, bool, error) {
	c, err := LoadChangeBySlug(openspecDir, arg)
	if err != nil {
		// Not a local slug — classify as an issue reference (or fail loud).
		e, err := classifyArg(arg, openspecDir, repo)
		return e, false, err
	}

	refs, err := LoadRefs(c.Dir)
	if err != nil {
		return linkEntry{}, false, err
	}
	if _, _, ok := changeRef(c.Targets, refs); ok {
		e, err := classifyArg(arg, openspecDir, repo)
		return e, false, err
	}

	// No ref yet: sync it first, then treat the resulting ref as the child to
	// relate — matching runLink's slug path (specsync.Sync), except automatic
	// instead of requiring the operator to sync it themselves beforehand.
	prov := providerFor("")
	syncRes, err := Sync(ctx, Options{
		OpenSpecDir: openspecDir,
		Provider:    prov,
		Slug:        c.Slug,
		DryRun:      dryRun,
		Labels:      labels,
	})
	if err != nil {
		return linkEntry{}, false, fmt.Errorf("sync %q before attaching to epic: %w", arg, err)
	}
	if len(syncRes.Items) == 0 || syncRes.Items[0].URL == "" {
		return linkEntry{}, false, fmt.Errorf("sync %q produced no issue", arg)
	}
	url := syncRes.Items[0].URL
	ref := Ref{Provider: prov.Name(), ID: numberFromURL(url), URL: url}
	return linkEntry{kind: kindSlug, ref: ref, slug: c.Slug, slugDir: c.Dir}, true, nil
}

// epicBaseBody is the fixed prose portion of an epic's roll-up body — the
// part before the managed "## Related" section that lists its children when
// the provider has no sub-issues.
// There is no proposal.md for an epic (it is not a spec); this whole body is
// specsync-owned and regenerated in full on every `specsync epic` run, so a
// manual edit to it is overwritten on the next run.
func epicBaseBody(title string, subIssues bool) string {
	where := "in the Related section below"
	if subIssues {
		where = "as sub-issues; any that cannot be nested are listed in the Related section below"
	}
	return fmt.Sprintf(
		"Coordination epic for **%s**, created by `specsync epic`.\n\n"+
			"This body is regenerated on every run — manual edits are overwritten. "+
			"Children are tracked %s.",
		title, where,
	)
}

// stripLeadingMarker removes a leading specsync identity-marker line (and the
// blank line after it), if present. Push always prepends a fresh marker via
// renderBody, so a body fetched via IssueReader.Get — which may already carry
// one from a prior push — must have it stripped first, or the marker
// duplicates a little more on every re-run.
func stripLeadingMarker(body string) string {
	trimmed := strings.TrimLeft(body, "\n")
	if !strings.HasPrefix(trimmed, "<!-- specsync:change=") {
		return body
	}
	idx := strings.Index(trimmed, "-->")
	if idx < 0 {
		return body
	}
	return strings.TrimLeft(trimmed[idx+len("-->"):], "\n")
}

// leadingMarkerSlug is the change slug in body's leading identity marker, or
// "" when there is none (an empty marker counts as none).
func leadingMarkerSlug(body string) string {
	trimmed := strings.TrimLeft(body, "\n")
	const prefix = "<!-- specsync:change="
	if !strings.HasPrefix(trimmed, prefix) {
		return ""
	}
	end := strings.Index(trimmed, "-->")
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(trimmed[len(prefix):end])
}

// PushRelatedEdit fetches an existing issue by ref, adds others to its
// "## Related" section (keeping the entries already there), and pushes the
// edited body back — the reference-edit sequence shared by `link`'s issue-reference path and
// `epic`'s child wiring, so neither duplicates the other's ~15 lines. slug is
// the real change slug when ref is a change's own issue (preserving its
// identity marker), or "" for a bare issue reference with no local change.
func PushRelatedEdit(ctx context.Context, provider WorkProvider, ref Ref, slug string, others []Ref) (Ref, error) {
	reader, ok := provider.(IssueReader)
	if !ok {
		return Ref{}, fmt.Errorf("provider %T does not support reading issues", provider)
	}
	item, err := reader.Get(ctx, ref.ID)
	if err != nil {
		return Ref{}, fmt.Errorf("fetch issue %s: %w", ref.URL, err)
	}
	if slug == "" {
		// A bare reference may still be another checkout's change: keep its identity.
		slug = leadingMarkerSlug(item.Body)
	}
	edited := AddRelatedSection(stripLeadingMarker(item.Body), others)
	// The edit only touches the body: the child's labels are someone else's
	// (its own sync's, or the team's), so they are left exactly as they are.
	workItem := WorkItem{
		Slug:       slug,
		Title:      item.Title,
		Body:       edited,
		KeepLabels: true,
	}
	return provider.Push(ctx, workItem, &ref)
}

// relatedHeading matches a "## Related" heading line, spacing and case aside.
var relatedHeading = regexp.MustCompile(`(?i)^##\s+related\s*$`)

// markdownHeading matches an ATX heading line: one to six # then a space.
var markdownHeading = regexp.MustCompile(`^ {0,3}#{1,6}(\s|$)`)

// AddRelatedSection adds refs to body's "## Related" section, keeping every
// line already there (blank lines included) and skipping a ref the section
// already names, as a link, a URL or owner/repo#N. Without a section it
// appends one. CRLF line endings are read as LF.
func AddRelatedSection(body string, refs []Ref) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	fenced := make([]bool, len(lines)) // inside (or opening/closing) a fenced code block
	in := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced[i], in = true, !in
			continue
		}
		fenced[i] = in
	}
	start := -1
	for i, l := range lines {
		if !fenced[i] && relatedHeading.MatchString(strings.TrimSpace(l)) {
			start = i
			break
		}
	}
	end := len(lines)
	if start >= 0 {
		for i := start + 1; i < len(lines); i++ {
			if !fenced[i] && markdownHeading.MatchString(lines[i]) {
				end = i
				break
			}
		}
	}
	var section []string
	if start >= 0 {
		section = lines[start+1 : end]
	}
	var add []string
	for _, r := range refs {
		if !relatedNames(section, r) && !relatedNames(add, r) {
			add = append(add, "- "+refLabel(r))
		}
	}
	if len(add) == 0 {
		return body
	}
	if start < 0 {
		return strings.TrimRight(body, "\n") + "\n\n## Related\n\n" + strings.Join(add, "\n") + "\n"
	}
	// Insert after the section's last non-blank line.
	at := start + 1
	for i := end - 1; i > start; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			at = i + 1
			break
		}
	}
	if at == start+1 {
		add = append([]string{""}, add...) // a heading with nothing under it yet
	}
	out := append(append(append([]string{}, lines[:at]...), add...), lines[at:]...)
	return strings.Join(out, "\n")
}

// relatedNames reports whether one of lines names ref: its URL, or its
// owner/repo#N as a whole token.
func relatedNames(lines []string, ref Ref) bool {
	var key *regexp.Regexp
	if k := refKey(ref); k != "" {
		key = regexp.MustCompile(`(?i)(^|[^\w./-])` + regexp.QuoteMeta(k) + `(\D|$)`)
	}
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if ref.URL != "" && (strings.Contains(strings.ToLower(t), "("+strings.ToLower(ref.URL)+")") || strings.EqualFold(strings.TrimPrefix(t, "- "), ref.URL)) {
			return true
		}
		if key != nil && key.MatchString(t) {
			return true
		}
	}
	return false
}

// sameIssueURL compares two issue URLs, ignoring case and a trailing slash.
func sameIssueURL(a, b string) bool {
	return a != "" && strings.EqualFold(strings.TrimSuffix(a, "/"), strings.TrimSuffix(b, "/"))
}
