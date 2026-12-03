package specsync

import (
	"context"
	"fmt"
	"strings"
)

// SliceProjector is an optional provider capability: nest one issue under
// another as a sub-issue, record that one issue is blocked by another, and read
// both back so a run can skip what already exists. A provider without it gets
// the slices listed in the change's issue body.
//
// FindSlice finds a slice child by its slug marker under the parent the caller
// already holds (the change's issue), so the lookup never depends on finding
// the parent again; it returns an error rather than nil when it cannot tell.
type SliceProjector interface {
	FindSlice(ctx context.Context, parent Ref, slug string) (*Ref, error)
	LinkSubIssue(ctx context.Context, parent, child Ref) error
	IsSubIssue(ctx context.Context, parent, child Ref) (bool, error)
	AddBlockedByRef(ctx context.Context, issue, blocker Ref) error
	BlockedByRefs(ctx context.Context, issue Ref) ([]Ref, error)
}

// LabelPlanner is an optional provider capability: report the labels a push of
// item would add to and remove from existing (nil: a new issue), reading only.
// Dry runs use it to show the label delta.
type LabelPlanner interface {
	PlanLabels(ctx context.Context, item WorkItem, existing *Ref) (add, remove []string, err error)
}

// SliceProjection reports what projecting a change's slices did, or on a dry
// run would do.
type SliceProjection struct {
	Actions  []string
	Children map[int]Ref
	// Failed names each step that did not complete; the next run retries them.
	Failed []string
	// Fallback is true when the provider cannot nest issues; the slices belong
	// in the change's issue body instead (see SlicesSection).
	Fallback bool
}

// sliceChildItem is the work item for one slice's child issue. Its labels go
// through the same -labels opt-in as every other push.
func sliceChildItem(c Change, s Slice, parent Ref, labels bool) WorkItem {
	return WorkItem{
		Slug:          sliceChildSlug(c.Slug, s.N),
		Title:         sliceChildTitle(c, s),
		Body:          sliceChildBody(c, s, parent),
		Labels:        []string{"specsync", "type:slice"},
		KindLabel:     "type:slice",
		ManagedLabels: labels,
	}
}

func sliceChildSlug(changeSlug string, n int) string {
	return fmt.Sprintf("%s:slice-%d", changeSlug, n)
}

// SlicesSection lists a plan's slices for an issue body, or "" without slices.
func SlicesSection(plan SlicePlan) string {
	if len(plan.Slices) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Slices\n\n")
	for _, s := range plan.Slices {
		fmt.Fprintf(&b, "- Slice %d: %s", s.N, s.Title)
		if s.Contract != "" {
			fmt.Fprintf(&b, " — %s", s.Contract)
		}
		if len(s.After) > 0 {
			fmt.Fprintf(&b, " (after %s)", JoinSliceNumbers(s.After))
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// JoinSliceNumbers renders slice numbers as "1, 2".
func JoinSliceNumbers(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = fmt.Sprint(n)
	}
	return strings.Join(parts, ", ")
}

// ProjectSlices projects a change's declared slices through the provider: one
// child issue per slice, each nested under the change's issue, and each `after`
// as a blocked-by edge. It heals on every run: a child is found by its slug
// marker, and a missing nesting or edge is added while an existing one is left
// alone, so a failed step is retried next time and a second run changes
// nothing. Every failure is collected and returned together. A change without
// slices projects nothing. specsync never adds a slice the author did not
// declare. labels is the -labels opt-in: only with it does a child get the
// specsync and type:slice labels.
func ProjectSlices(ctx context.Context, c Change, parent Ref, prov WorkProvider, dryRun, labels bool) (SliceProjection, error) {
	res := SliceProjection{Children: map[int]Ref{}}
	plan := ParseSlices(c.TasksMarkdown)
	if len(plan.Slices) == 0 {
		return res, nil
	}
	proj, ok := prov.(SliceProjector)
	if !ok {
		res.Fallback = true
		return res, nil
	}

	if dryRun {
		for _, s := range plan.Slices {
			res.Actions = append(res.Actions, sliceDryRunAction(ctx, c, s, parent, prov, proj, labels))
		}
		for _, s := range plan.Slices {
			for _, a := range s.After {
				res.Actions = append(res.Actions, fmt.Sprintf("slice %d: blocked by slice %d", s.N, a))
			}
		}
		return res, nil
	}

	fail := func(format string, args ...any) {
		res.Failed = append(res.Failed, fmt.Sprintf(format, args...))
	}
	for _, s := range plan.Slices {
		existing, err := proj.FindSlice(ctx, parent, sliceChildSlug(c.Slug, s.N))
		if err != nil {
			fail("slice %d: find child issue: %v", s.N, err)
			continue
		}
		ref, err := prov.Push(ctx, sliceChildItem(c, s, parent, labels), existing)
		if err != nil {
			fail("slice %d: push child issue: %v", s.N, err)
			continue
		}
		res.Children[s.N] = ref
		verb := "updated"
		if existing == nil {
			verb = "created"
		}
		res.Actions = append(res.Actions, fmt.Sprintf("slice %d: %s %s", s.N, verb, ref.URL))
	}
	for _, s := range plan.Slices {
		child, ok := res.Children[s.N]
		if !ok {
			continue
		}
		nested, err := proj.IsSubIssue(ctx, parent, child)
		if err != nil {
			fail("slice %d: read whether it is nested under %s: %v", s.N, parent.URL, err)
		} else if !nested {
			if err := proj.LinkSubIssue(ctx, parent, child); err != nil {
				fail("slice %d: nest %s under %s: %v (the child exists; the next run finds it by its marker and nests it)", s.N, child.URL, parent.URL, err)
			} else {
				res.Actions = append(res.Actions, fmt.Sprintf("slice %d: nested under %s", s.N, parent.URL))
			}
		}
		if len(s.After) == 0 {
			continue
		}
		have, err := proj.BlockedByRefs(ctx, child)
		if err != nil {
			fail("slice %d: read blocked-by edges: %v", s.N, err)
			continue
		}
		for _, a := range s.After {
			blocker, ok := res.Children[a]
			if !ok {
				continue
			}
			if refsContain(have, blocker) {
				continue
			}
			if err := proj.AddBlockedByRef(ctx, child, blocker); err != nil {
				fail("slice %d: blocked by slice %d: %v", s.N, a, err)
				continue
			}
			res.Actions = append(res.Actions, fmt.Sprintf("slice %d: blocked by slice %d", s.N, a))
		}
	}
	if len(res.Failed) > 0 {
		return res, fmt.Errorf("%d slice projection step(s) failed: %s", len(res.Failed), strings.Join(res.Failed, "; "))
	}
	return res, nil
}

// sliceDryRunAction previews one slice child: whether it is created or
// updated, and the labels the push would add and remove. When the child cannot
// be looked up (a dry run cannot read everything), it says what a run without
// -labels does to an existing child's labels instead.
func sliceDryRunAction(ctx context.Context, c Change, s Slice, parent Ref, prov WorkProvider, proj SliceProjector, labels bool) string {
	item := sliceChildItem(c, s, parent, labels)
	existing, err := proj.FindSlice(ctx, parent, item.Slug)
	var action string
	switch {
	case err != nil:
		action = fmt.Sprintf("slice %d: create or update child issue %q, sub-issue of %s", s.N, item.Title, parent.URL)
	case existing == nil:
		action = fmt.Sprintf("slice %d: create child issue %q, sub-issue of %s", s.N, item.Title, parent.URL)
	default:
		action = fmt.Sprintf("slice %d: update child issue %s, sub-issue of %s", s.N, existing.URL, parent.URL)
	}
	var add, remove []string
	planned := false
	if lp, ok := prov.(LabelPlanner); ok && err == nil {
		if a, r, perr := lp.PlanLabels(ctx, item, existing); perr == nil {
			add, remove, planned = a, r, true
		}
	}
	if !planned {
		add = desiredLabels(item)
	}
	if len(add) > 0 {
		action += ", add labels " + strings.Join(add, ", ")
	}
	if len(remove) > 0 {
		action += ", remove labels " + strings.Join(remove, ", ")
	}
	if !planned && !labels {
		action += " (without -labels, an existing child loses its specsync and type:slice labels)"
	}
	return action
}

func refsContain(refs []Ref, want Ref) bool {
	for _, r := range refs {
		if (r.URL != "" && r.URL == want.URL) || (r.URL == "" && r.ID == want.ID) {
			return true
		}
	}
	return false
}

func sliceChildTitle(c Change, s Slice) string {
	return fmt.Sprintf("%s — slice %d: %s", c.Title, s.N, s.Title)
}

func sliceChildBody(c Change, s Slice, parent Ref) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Slice %d of %s", s.N, parent.URL)
	if s.Contract != "" {
		fmt.Fprintf(&b, "\n\nContract: %s", s.Contract)
	}
	if s.Budget != "" {
		fmt.Fprintf(&b, "\n\nBudget: %s", s.Budget)
	}
	if len(s.After) > 0 {
		fmt.Fprintf(&b, "\n\nAfter slice %s.", JoinSliceNumbers(s.After))
	}
	return b.String()
}
