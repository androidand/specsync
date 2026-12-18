package specsync

import (
	"context"
	"fmt"
	"strings"
)

// IssueLinkKind is the relation `specsync link` sets between two issues.
type IssueLinkKind string

const (
	LinkBlockedBy IssueLinkKind = "blocked-by"
	LinkBlocks    IssueLinkKind = "blocks"
	LinkRelated   IssueLinkKind = "related"
)

// IssueDeps is the native dependency capability of a tracker.
type IssueDeps interface {
	BlockedByRefs(ctx context.Context, issue Ref) ([]Ref, error)
	AddBlockedByRef(ctx context.Context, issue, blocker Ref) error
}

// IssueLinkOptions says how to reach each issue's tracker. Deps is used for
// blocked-by and blocks, Provider for related; each is given the issue's repo.
type IssueLinkOptions struct {
	Deps     func(repo string) IssueDeps
	Provider func(repo string) WorkProvider
	DryRun   bool
}

// IssueLinkOutcome reports one link: Already is true when the edge existed.
type IssueLinkOutcome struct {
	Already bool
}

// LinkIssues sets the relation between two tracker issues, neither of which
// needs a local change. It is idempotent: an existing edge is reported.
func LinkIssues(ctx context.Context, opts IssueLinkOptions, subject Ref, kind IssueLinkKind, other Ref) (IssueLinkOutcome, error) {
	switch kind {
	case LinkBlockedBy:
		return linkBlockedBy(ctx, opts, subject, other)
	case LinkBlocks:
		return linkBlockedBy(ctx, opts, other, subject)
	case LinkRelated:
		return linkRelated(ctx, opts, subject, other)
	}
	return IssueLinkOutcome{}, fmt.Errorf("unknown link kind %q", kind)
}

func linkBlockedBy(ctx context.Context, opts IssueLinkOptions, issue, blocker Ref) (IssueLinkOutcome, error) {
	if opts.Deps == nil {
		return IssueLinkOutcome{}, fmt.Errorf("no dependency support for %s", refKey(issue))
	}
	deps := opts.Deps(repoFromKey(issue.Provider))
	if deps == nil {
		return IssueLinkOutcome{}, fmt.Errorf("%s: tracker has no native dependencies", refKey(issue))
	}
	existing, err := deps.BlockedByRefs(ctx, issue)
	if err != nil {
		return IssueLinkOutcome{}, fmt.Errorf("read dependencies of %s: %w", refKey(issue), err)
	}
	for _, r := range existing {
		if sameIssue(r, blocker) {
			return IssueLinkOutcome{Already: true}, nil
		}
	}
	if opts.DryRun {
		return IssueLinkOutcome{}, nil
	}
	if err := deps.AddBlockedByRef(ctx, issue, blocker); err != nil {
		return IssueLinkOutcome{}, fmt.Errorf("%s blocked by %s: %w", refKey(issue), refKey(blocker), err)
	}
	return IssueLinkOutcome{}, nil
}

func sameIssue(a, b Ref) bool {
	return a.ID == b.ID && repoFromKey(a.Provider) == repoFromKey(b.Provider)
}

func linkRelated(ctx context.Context, opts IssueLinkOptions, a, b Ref) (IssueLinkOutcome, error) {
	already := true
	for _, side := range [][2]Ref{{a, b}, {b, a}} {
		self, peer := side[0], side[1]
		if opts.Provider == nil {
			return IssueLinkOutcome{}, fmt.Errorf("no provider for %s", refKey(self))
		}
		p := opts.Provider(repoFromKey(self.Provider))
		reader, ok := p.(IssueReader)
		if !ok {
			return IssueLinkOutcome{}, fmt.Errorf("provider for %s cannot read issues", refKey(self))
		}
		item, err := reader.Get(ctx, self.ID)
		if err != nil {
			return IssueLinkOutcome{}, fmt.Errorf("fetch issue %s: %w", self.URL, err)
		}
		if relatedAlready(item.Body, peer) {
			continue
		}
		already = false
		if opts.DryRun {
			continue
		}
		if _, err := PushRelatedEdit(ctx, p, self, "", []Ref{peer}); err != nil {
			return IssueLinkOutcome{}, fmt.Errorf("edit %s: %w", self.URL, err)
		}
	}
	return IssueLinkOutcome{Already: already}, nil
}

func relatedAlready(body string, peer Ref) bool {
	stripped := stripLeadingMarker(body)
	return AddRelatedSection(stripped, []Ref{peer}) == strings.ReplaceAll(stripped, "\r\n", "\n")
}

// NativeBlockedBy reads the native blocked-by edges of issues, whether or not
// they have a change. The result maps owner/repo#N to the keys of its blockers;
// an issue that has none, or cannot be read, is left out.
func NativeBlockedBy(ctx context.Context, deps func(repo string) IssueDeps, issues []Ref) map[string][]string {
	out := map[string][]string{}
	for _, issue := range issues {
		key := refKey(issue)
		if key == "" || deps == nil {
			continue
		}
		d := deps(repoFromKey(issue.Provider))
		if d == nil {
			continue
		}
		blockers, err := d.BlockedByRefs(ctx, issue)
		if err != nil {
			continue
		}
		for _, b := range blockers {
			if bk := refKey(b); bk != "" {
				out[key] = append(out[key], bk)
			}
		}
	}
	return out
}

// ResolveLinkRef resolves a `link` argument (slug, #N, owner/repo#N or URL) to
// the issue it names. repo resolves a bare #N.
func ResolveLinkRef(openspecDir, repo, arg string) (Ref, error) {
	e, err := classifyArg(arg, openspecDir, repo)
	if err != nil {
		return Ref{}, fmt.Errorf("classify %q: %w", arg, err)
	}
	return e.ref, nil
}
