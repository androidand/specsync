package specsync

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// fakeGH is a stateful stand-in for the gh CLI, enough of it for every push
// path (change, epic, slice, spin-off) to run against the real GitHubProvider:
// issues with bodies and labels, native sub-issues, and a log of every label
// specsync added or removed.
type fakeGH struct {
	issues  map[int]*fakeGHIssue
	next    int
	parent  map[int]int // child number -> parent number
	added   []string    // every label added (create --label, edit --add-label)
	removed []string    // every label removed (edit --remove-label)
	created []string    // every label created (label create)

	searchMisses  bool // the search index lags: every --search listing is empty
	failLinks     int  // fail this many addSubIssue calls
	failSubIssues bool // fail every subIssues read
}

type fakeGHIssue struct {
	title, body string
	labels      []string
}

func newFakeGH() *fakeGH { return &fakeGH{issues: map[int]*fakeGHIssue{}, parent: map[int]int{}} }

func (f *fakeGH) url(n int) string { return fmt.Sprintf("https://github.com/o/r/issues/%d", n) }

func (f *fakeGH) seed(body string, labels ...string) Ref {
	f.next++
	f.issues[f.next] = &fakeGHIssue{title: "seeded", body: body, labels: labels}
	return Ref{Provider: "github:o/r", ID: strconv.Itoa(f.next), URL: f.url(f.next)}
}

func (f *fakeGH) labelsOf(ref Ref) []string {
	n, _ := strconv.Atoi(ref.ID)
	l := append([]string(nil), f.issues[n].labels...)
	sort.Strings(l)
	return l
}

func (f *fakeGH) provider() *GitHubProvider { return NewGitHubProviderFuncWithRepo("o/r", f.run) }

var graphqlNumber = regexp.MustCompile(`number=(\d+)`)

func (f *fakeGH) run(_ context.Context, args ...string) (string, error) {
	flags := func(name string) []string {
		var out []string
		for i := 0; i+1 < len(args); i++ {
			if args[i] == name {
				out = append(out, args[i+1])
			}
		}
		return out
	}
	one := func(name string) string {
		if v := flags(name); len(v) > 0 {
			return v[len(v)-1]
		}
		return ""
	}
	view := func(n int) string {
		iss := f.issues[n]
		type label struct {
			Name string `json:"name"`
		}
		labels := []label{}
		for _, l := range iss.labels {
			labels = append(labels, label{l})
		}
		b, _ := json.Marshal(map[string]any{"number": n, "url": f.url(n), "title": iss.title, "body": iss.body, "state": "OPEN", "labels": labels})
		return string(b)
	}
	switch {
	case args[0] == "label" && args[1] == "create":
		f.created = append(f.created, args[2])
		return "", nil
	case args[0] == "issue" && args[1] == "list":
		// The marker filter in findMarker is the proof; the search is a hint.
		if f.searchMisses && one("--search") != "" {
			return "[]", nil
		}
		want := one("--label")
		var items []json.RawMessage
		for n := 1; n <= f.next; n++ {
			iss, ok := f.issues[n]
			if !ok || (want != "" && !containsStr2(iss.labels, want)) {
				continue
			}
			items = append(items, json.RawMessage(view(n)))
		}
		b, _ := json.Marshal(items)
		if len(items) == 0 {
			return "[]", nil
		}
		return string(b), nil
	case args[0] == "issue" && args[1] == "create":
		f.next++
		f.issues[f.next] = &fakeGHIssue{title: one("--title"), body: one("--body"), labels: flags("--label")}
		f.added = append(f.added, flags("--label")...)
		return f.url(f.next), nil
	case args[0] == "issue" && args[1] == "view":
		n, _ := strconv.Atoi(args[2])
		if _, ok := f.issues[n]; !ok {
			return "", fmt.Errorf("no issue %d", n)
		}
		return view(n), nil
	case args[0] == "issue" && args[1] == "edit":
		n, _ := strconv.Atoi(args[2])
		iss := f.issues[n]
		if t := one("--title"); t != "" {
			iss.title = t
		}
		if b := one("--body"); b != "" {
			iss.body = b
		}
		for _, l := range flags("--remove-label") {
			f.removed = append(f.removed, l)
			var keep []string
			for _, have := range iss.labels {
				if have != l {
					keep = append(keep, have)
				}
			}
			iss.labels = keep
		}
		for _, l := range flags("--add-label") {
			f.added = append(f.added, l)
			iss.labels = append(iss.labels, l)
		}
		return "", nil
	case args[0] == "api" && args[1] == "graphql":
		joined := strings.Join(args, " ")
		num := 0
		if m := graphqlNumber.FindStringSubmatch(joined); m != nil {
			num, _ = strconv.Atoi(m[1])
		}
		switch {
		case strings.Contains(joined, "addSubIssue"):
			if f.failLinks > 0 {
				f.failLinks--
				return "", fmt.Errorf("addSubIssue: something went wrong")
			}
			var issueID, subID int
			for _, v := range flags("-f") {
				if s, ok := strings.CutPrefix(v, "issueId="); ok {
					issueID, _ = strconv.Atoi(s)
				}
				if s, ok := strings.CutPrefix(v, "subIssueId="); ok {
					subID, _ = strconv.Atoi(s)
				}
			}
			f.parent[subID] = issueID
			return `{"data":{}}`, nil
		case strings.Contains(joined, "subIssues"):
			if f.failSubIssues {
				return "", fmt.Errorf("readSubIssues: something went wrong")
			}
			var nodes []string
			for child, p := range f.parent {
				if p == num {
					b, _ := json.Marshal(map[string]any{"number": child, "url": f.url(child), "body": f.issues[child].body})
					nodes = append(nodes, string(b))
				}
			}
			return `{"data":{"repository":{"issue":{"subIssues":{"nodes":[` + strings.Join(nodes, ",") + `]}}}}}`, nil
		case strings.Contains(joined, "parent {"):
			if p, ok := f.parent[num]; ok {
				return fmt.Sprintf(`{"data":{"repository":{"issue":{"parent":{"url":%q}}}}}`, f.url(p)), nil
			}
			return `{"data":{"repository":{"issue":{"parent":null}}}}`, nil
		case strings.Contains(joined, "issue(number: $number) {\n\t\t\t\t\tid"):
			return fmt.Sprintf(`{"data":{"repository":{"issue":{"id":"%d"}}}}`, num), nil
		}
		return `{"data":{}}`, nil
	}
	return "", nil
}

// managedOnly keeps the labels specsync writes on some push path: the
// always-managed ones plus the epic and slice kind labels.
func managedOnly(labels []string) []string {
	var out []string
	for _, l := range labels {
		if managedLabel(l) || l == "type:epic" || l == "type:slice" {
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out
}

// pushPath runs one push path against a fake gh and returns the issue it
// produced. labels is the -labels opt-in.
type pushPath struct {
	name string
	run  func(t *testing.T, gh *fakeGH, labels bool) Ref
	want []string // managed labels on the issue with -labels
}

func changeDir(t *testing.T, slug, tasks string) string {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "changes", slug, "proposal.md"), "# Do the thing\n\n## Why\n\nBecause.\n")
	mustWrite(t, filepath.Join(root, "changes", slug, "tasks.md"), tasks)
	return root
}

func syncChange(t *testing.T, gh *fakeGH, root, slug string, labels bool) Ref {
	t.Helper()
	res, err := Sync(context.Background(), Options{OpenSpecDir: root, Provider: gh.provider(), Slug: slug, Labels: labels})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(res.Items) == 0 || res.Items[0].URL == "" {
		t.Fatalf("sync produced no issue: %+v", res)
	}
	url := res.Items[0].URL
	return Ref{Provider: "github:o/r", ID: numberFromURL(url), URL: url}
}

var pushPaths = []pushPath{
	{
		name: "change",
		run: func(t *testing.T, gh *fakeGH, labels bool) Ref {
			root := changeDir(t, "do-thing", "## 1. Work\n- [ ] 1.1 a\n")
			return syncChange(t, gh, root, "do-thing", labels)
		},
		want: []string{"specsync", "stage:active"},
	},
	{
		name: "epic",
		run: func(t *testing.T, gh *fakeGH, labels bool) Ref {
			child := gh.seed("child body")
			res, err := Epic(context.Background(), EpicOptions{
				OpenSpecDir:      t.TempDir(),
				Title:            "Q3 auth rework",
				Repo:             "o/r",
				Children:         []string{child.URL},
				Labels:           labels,
				EpicProvider:     gh.provider(),
				ChildProviderFor: func(string) WorkProvider { return gh.provider() },
			})
			if err != nil {
				t.Fatalf("Epic: %v", err)
			}
			return res.Ref
		},
		want: []string{"specsync", "type:epic"},
	},
	{
		name: "slice",
		run: func(t *testing.T, gh *fakeGH, labels bool) Ref {
			parent := gh.seed(marker("big") + "\n\nparent")
			c := Change{Slug: "big", Title: "Big", TasksMarkdown: "## Slice 1: Parser\ncontract: parse\n- [ ] a\n"}
			res, err := ProjectSlices(context.Background(), c, parent, gh.provider(), false, labels)
			if err != nil || len(res.Failed) > 0 {
				t.Fatalf("ProjectSlices: %v %v", err, res.Failed)
			}
			return res.Children[1]
		},
		want: []string{"specsync", "type:slice"},
	},
	{
		name: "spin-off",
		run: func(t *testing.T, gh *fakeGH, labels bool) Ref {
			root := changeDir(t, "parent-change", "- [ ] 1.1 found a bug in X\n")
			res, err := Spinoff(context.Background(), SpinoffOptions{OpenSpecDir: root, Parent: "parent-change", TaskIndex: 1, Kind: "bug"})
			if err != nil {
				t.Fatalf("Spinoff: %v", err)
			}
			return syncChange(t, gh, root, res.ChildSlug, labels)
		},
		want: []string{"specsync", "stage:active"},
	},
}

func TestNoPushPathAddsAManagedLabelWithoutOptIn(t *testing.T) {
	for _, pp := range pushPaths {
		t.Run(pp.name, func(t *testing.T) {
			gh := newFakeGH()
			ref := pp.run(t, gh, false)
			if got := managedOnly(gh.added); len(got) != 0 {
				t.Fatalf("labels added without -labels: %v", got)
			}
			if got := managedOnly(gh.created); len(got) != 0 {
				t.Fatalf("labels created without -labels: %v", got)
			}
			if got := gh.labelsOf(ref); len(got) != 0 {
				t.Fatalf("issue labels = %v, want none", got)
			}
		})
	}
}

func TestWithOptInPushPathsKeepTodaysLabels(t *testing.T) {
	for _, pp := range pushPaths {
		t.Run(pp.name, func(t *testing.T) {
			gh := newFakeGH()
			ref := pp.run(t, gh, true)
			if got := managedOnly(gh.labelsOf(ref)); strings.Join(got, ",") != strings.Join(pp.want, ",") {
				t.Fatalf("issue labels = %v, want %v", got, pp.want)
			}
		})
	}
}

func TestRemovedSliceLabelStaysRemoved(t *testing.T) {
	gh := newFakeGH()
	parent := gh.seed(marker("big") + "\n\nparent")
	c := Change{Slug: "big", Title: "Big", TasksMarkdown: "## Slice 1: Parser\ncontract: parse\n- [ ] a\n"}
	first, err := ProjectSlices(context.Background(), c, parent, gh.provider(), false, true)
	if err != nil || len(first.Failed) > 0 {
		t.Fatalf("ProjectSlices: %v %v", err, first.Failed)
	}
	child := first.Children[1]
	n, _ := strconv.Atoi(child.ID)
	gh.issues[n].labels = []string{"specsync"} // someone removed type:slice
	gh.added = nil

	again, err := ProjectSlices(context.Background(), c, parent, gh.provider(), false, false)
	if err != nil || len(again.Failed) > 0 {
		t.Fatalf("ProjectSlices: %v %v", err, again.Failed)
	}
	if again.Children[1].ID != child.ID {
		t.Fatalf("the unlabelled slice must be found again, not duplicated: %v vs %v", again.Children[1], child)
	}
	if len(gh.added) != 0 || containsStr2(gh.labelsOf(child), "type:slice") {
		t.Fatalf("type:slice came back: added=%v labels=%v", gh.added, gh.labelsOf(child))
	}
}

func TestRelatedEditLeavesTheChildsLabelsUntouched(t *testing.T) {
	for _, labels := range []bool{false, true} {
		t.Run(fmt.Sprintf("labels=%v", labels), func(t *testing.T) {
			gh := newFakeGH()
			child := gh.seed(marker("child")+"\n\nchild body", "specsync", "stage:active", "type:docs")
			_, err := Epic(context.Background(), EpicOptions{
				OpenSpecDir:      t.TempDir(),
				Title:            "Q3 auth rework",
				Repo:             "o/r",
				Children:         []string{child.URL},
				Labels:           labels,
				EpicProvider:     gh.provider(),
				ChildProviderFor: func(string) WorkProvider { return gh.provider() },
			})
			if err != nil {
				t.Fatalf("Epic: %v", err)
			}
			n, _ := strconv.Atoi(child.ID)
			if !strings.Contains(gh.issues[n].body, "## Related") {
				t.Fatalf("child was not wired to the epic:\n%s", gh.issues[n].body)
			}
			if got := gh.labelsOf(child); strings.Join(got, ",") != "specsync,stage:active,type:docs" {
				t.Fatalf("child labels = %v, want them untouched", got)
			}
		})
	}
}

func TestATeamsOwnTypeLabelSurvivesASync(t *testing.T) {
	for _, labels := range []bool{false, true} {
		t.Run(fmt.Sprintf("labels=%v", labels), func(t *testing.T) {
			gh := newFakeGH()
			gh.seed(marker("do-thing")+"\n\nold body", "type:docs", "type:feature", "kind:chore", "specsync")
			root := changeDir(t, "do-thing", "## 1. Work\n- [ ] 1.1 a\n")
			ref := syncChange(t, gh, root, "do-thing", labels)
			got := gh.labelsOf(ref)
			for _, own := range []string{"type:docs", "type:feature", "kind:chore"} {
				if !containsStr2(got, own) {
					t.Fatalf("team label %s removed: %v (removed %v)", own, got, gh.removed)
				}
			}
			if !labels && containsStr2(got, "specsync") {
				t.Fatalf("without -labels the managed specsync label is removed: %v", got)
			}
		})
	}
}

func TestDesiredLabels(t *testing.T) {
	cases := []struct {
		name string
		item WorkItem
		want []string // nil: leave the labels as they are
	}{
		{"default, no opt-in", WorkItem{Stage: "active"}, []string{}},
		{"default, opt-in", WorkItem{Stage: "active", ManagedLabels: true}, []string{"specsync", "stage:active"}},
		{"priority without opt-in", WorkItem{Stage: "active", Priority: 2}, []string{"priority:2"}},
		{"epic, no opt-in", WorkItem{Labels: []string{"specsync", "type:epic"}, KindLabel: "type:epic"}, []string{}},
		{"epic, opt-in", WorkItem{Labels: []string{"specsync", "type:epic"}, KindLabel: "type:epic", ManagedLabels: true}, []string{"specsync", "type:epic"}},
		{"unmanaged requested labels pass", WorkItem{Labels: []string{"type:docs", "kind:bug", "type:slice"}, KindLabel: "type:epic"}, []string{"type:docs", "kind:bug", "type:slice"}},
		{"requested priority without opt-in", WorkItem{Labels: []string{"specsync", "stage:active", "priority:2"}}, []string{"priority:2"}},
		{"keep labels", WorkItem{Labels: []string{"specsync", "type:docs"}, KeepLabels: true}, nil},
		{"keep labels, opt-in", WorkItem{Stage: "active", ManagedLabels: true, KeepLabels: true}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := desiredLabels(tc.item)
			if (got == nil) != (tc.want == nil) || strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("desiredLabels = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestManagedLabelIsExactNamesOnly(t *testing.T) {
	cases := map[string]bool{
		"specsync": true, "stage:active": true, "priority:1": true,
		"type:epic": false, "type:slice": false, "kind:bug": false, "kind:task": false, "kind:followup": false,
		"type:docs": false, "type:feature": false, "kind:chore": false, "bug": false, "specsync-x": false,
	}
	for name, want := range cases {
		if got := managedLabel(name); got != want {
			t.Errorf("managedLabel(%q) = %v, want %v", name, got, want)
		}
	}
	epic := WorkItem{KindLabel: "type:epic"}
	for name, want := range map[string]bool{"type:epic": true, "specsync": true, "type:slice": false, "kind:bug": false, "type:epic-ish": false} {
		if got := managedBy(epic, name); got != want {
			t.Errorf("managedBy(epic, %q) = %v, want %v", name, got, want)
		}
	}
}

func TestLabelDeltaNilLeavesLabelsAndEmptyRemovesManagedOnly(t *testing.T) {
	gh := newFakeGH()
	ref := gh.seed("x", "specsync", "type:epic", "type:docs")
	p := gh.provider()
	add, remove, _, err := p.labelDelta(context.Background(), ref.ID, WorkItem{KeepLabels: true})
	if err != nil || add != nil || remove != nil {
		t.Fatalf("nil desired must change nothing: add=%v remove=%v err=%v", add, remove, err)
	}
	add, remove, _, err = p.labelDelta(context.Background(), ref.ID, WorkItem{Labels: []string{"specsync", "type:epic"}, KindLabel: "type:epic"})
	if err != nil || len(add) != 0 || strings.Join(remove, ",") != "specsync,type:epic" {
		t.Fatalf("an epic push without opt-in removes specsync and type:epic: add=%v remove=%v err=%v", add, remove, err)
	}
	add, remove, _, err = p.labelDelta(context.Background(), ref.ID, WorkItem{Stage: "active"})
	if err != nil || len(add) != 0 || strings.Join(remove, ",") != "specsync" {
		t.Fatalf("a change push removes specsync but never type:epic: add=%v remove=%v err=%v", add, remove, err)
	}
}

func TestProjectSlicesDryRunShowsTheLabelDelta(t *testing.T) {
	c := Change{Slug: "big", Title: "Big", TasksMarkdown: "## Slice 1: Parser\ncontract: parse\n- [ ] a\n"}

	// A new child: only the labels to add, and only with -labels.
	gh := newFakeGH()
	parent := gh.seed(marker("big") + "\n\nparent")
	off, _ := ProjectSlices(context.Background(), c, parent, gh.provider(), true, false)
	on, _ := ProjectSlices(context.Background(), c, parent, gh.provider(), true, true)
	if len(off.Actions) != 1 || !strings.Contains(off.Actions[0], "create child issue") || strings.Contains(off.Actions[0], "labels") {
		t.Fatalf("without -labels a new child's preview names no labels: %v", off.Actions)
	}
	if len(on.Actions) != 1 || !strings.HasSuffix(on.Actions[0], "add labels specsync, type:slice") {
		t.Fatalf("with -labels the preview names the labels to add: %v", on.Actions)
	}

	// An existing labelled child: a run without -labels removes them.
	child := gh.seed(marker("big:slice-1")+"\n\nchild", "specsync", "type:slice", "kind:bug")
	gh.parent[mustAtoi(child.ID)] = mustAtoi(parent.ID)
	off, _ = ProjectSlices(context.Background(), c, parent, gh.provider(), true, false)
	if len(off.Actions) != 1 || !strings.Contains(off.Actions[0], "update child issue "+child.URL) || !strings.HasSuffix(off.Actions[0], "remove labels specsync, type:slice") {
		t.Fatalf("without -labels the preview names the labels removed from the existing child: %v", off.Actions)
	}
	if len(gh.removed) != 0 || len(gh.added) != 0 {
		t.Fatalf("a dry run changed labels: added=%v removed=%v", gh.added, gh.removed)
	}
	on, _ = ProjectSlices(context.Background(), c, parent, gh.provider(), true, true)
	if len(on.Actions) != 1 || strings.Contains(on.Actions[0], "labels") {
		t.Fatalf("with -labels an already labelled child changes no labels: %v", on.Actions)
	}

	// A lookup the dry run cannot make: say what a run without -labels does.
	gh.searchMisses, gh.failSubIssues = true, true
	off, _ = ProjectSlices(context.Background(), c, parent, gh.provider(), true, false)
	if len(off.Actions) != 1 || !strings.Contains(off.Actions[0], "loses its specsync and type:slice labels") {
		t.Fatalf("without a lookup the preview still warns about removal: %v", off.Actions)
	}
}

// A change push never touches a kind label: a team's kind:bug, or a type:epic
// someone put on a change issue, survives with and without -labels.
func TestChangeSyncKeepsKindAndTypeEpicLabels(t *testing.T) {
	for _, labels := range []bool{false, true} {
		t.Run(fmt.Sprintf("labels=%v", labels), func(t *testing.T) {
			gh := newFakeGH()
			gh.seed(marker("do-thing")+"\n\nold body", "kind:bug", "type:epic", "type:slice")
			root := changeDir(t, "do-thing", "## 1. Work\n- [ ] 1.1 a\n")
			ref := syncChange(t, gh, root, "do-thing", labels)
			got := gh.labelsOf(ref)
			for _, own := range []string{"kind:bug", "type:epic", "type:slice"} {
				if !containsStr2(got, own) {
					t.Fatalf("%s removed by a change sync: %v (removed %v)", own, got, gh.removed)
				}
			}
		})
	}
}

// An epic push without -labels removes its own type:epic and specsync, and
// keeps a kind:bug someone added.
func TestEpicPushWithoutOptInRemovesOnlyItsOwnLabels(t *testing.T) {
	gh := newFakeGH()
	epic := gh.seed(marker("epic:q3-auth-rework")+"\n\nepic", "specsync", "type:epic", "kind:bug", "type:docs")
	res, err := Epic(context.Background(), EpicOptions{
		OpenSpecDir:      t.TempDir(),
		Title:            "Q3 auth rework",
		Repo:             "o/r",
		EpicProvider:     gh.provider(),
		ChildProviderFor: func(string) WorkProvider { return gh.provider() },
	})
	if err != nil {
		t.Fatalf("Epic: %v", err)
	}
	if res.Ref.ID != epic.ID {
		t.Fatalf("epic not converged: %v vs %v", res.Ref, epic)
	}
	if got := gh.labelsOf(epic); strings.Join(got, ",") != "kind:bug,type:docs" {
		t.Fatalf("epic labels = %v, want kind:bug,type:docs", got)
	}
}

func TestEpicDryRunReportsTheLabelDelta(t *testing.T) {
	gh := newFakeGH()
	epic := gh.seed(marker("epic:q3-auth-rework")+"\n\nepic", "specsync", "type:epic", "kind:bug")
	run := func(labels bool) *EpicResult {
		res, err := Epic(context.Background(), EpicOptions{
			OpenSpecDir:      t.TempDir(),
			Title:            "Q3 auth rework",
			Repo:             "o/r",
			DryRun:           true,
			Labels:           labels,
			EpicProvider:     gh.provider(),
			ChildProviderFor: func(string) WorkProvider { return gh.provider() },
		})
		if err != nil {
			t.Fatalf("Epic: %v", err)
		}
		return res
	}
	off := run(false)
	if len(off.LabelsAdd) != 0 || strings.Join(off.LabelsRemove, ",") != "specsync,type:epic" {
		t.Fatalf("without -labels: add=%v remove=%v, want removal of specsync,type:epic", off.LabelsAdd, off.LabelsRemove)
	}
	n := mustAtoi(epic.ID)
	gh.issues[n].labels = []string{"kind:bug"}
	on := run(true)
	if strings.Join(on.LabelsAdd, ",") != "specsync,type:epic" || len(on.LabelsRemove) != 0 {
		t.Fatalf("with -labels: add=%v remove=%v, want specsync,type:epic added", on.LabelsAdd, on.LabelsRemove)
	}
}

// Run 1 creates a slice child but fails to nest it; run 2, with the search
// index not yet showing the child, must find it and nest it rather than create
// a second one.
func TestSliceChildIsNotDuplicatedAfterAFailedNest(t *testing.T) {
	gh := newFakeGH()
	parent := gh.seed(marker("big") + "\n\nparent")
	c := Change{Slug: "big", Title: "Big", TasksMarkdown: "## Slice 1: Parser\ncontract: parse\n- [ ] a\n"}

	gh.failLinks = 1
	first, err := ProjectSlices(context.Background(), c, parent, gh.provider(), false, false)
	if err == nil || len(first.Failed) != 1 || !strings.Contains(first.Failed[0], "the next run finds it") {
		t.Fatalf("run 1 must report the failed nest: err=%v failed=%v", err, first.Failed)
	}
	child := first.Children[1]
	issues := len(gh.issues)

	gh.searchMisses = true
	second, err := ProjectSlices(context.Background(), c, parent, gh.provider(), false, false)
	if err != nil {
		t.Fatalf("run 2: %v %v", err, second.Failed)
	}
	if len(gh.issues) != issues || second.Children[1].ID != child.ID {
		t.Fatalf("run 2 created a second child: issues %d -> %d, child %v vs %v", issues, len(gh.issues), second.Children[1], child)
	}
	if gh.parent[mustAtoi(child.ID)] != mustAtoi(parent.ID) {
		t.Fatalf("run 2 did not nest the child: %v", gh.parent)
	}
	if !strings.Contains(strings.Join(second.Actions, "\n"), "slice 1: nested under") {
		t.Fatalf("run 2 must report the nest it healed: %v", second.Actions)
	}
}

// A sub-issue read that fails must stop the slice, not fall through to a create.
func TestSliceLookupFailsLoudlyRatherThanDuplicate(t *testing.T) {
	gh := newFakeGH()
	parent := gh.seed(marker("big") + "\n\nparent")
	c := Change{Slug: "big", Title: "Big", TasksMarkdown: "## Slice 1: Parser\ncontract: parse\n- [ ] a\n"}
	gh.searchMisses, gh.failSubIssues = true, true
	res, err := ProjectSlices(context.Background(), c, parent, gh.provider(), false, false)
	if err == nil || len(res.Failed) != 1 || !strings.Contains(res.Failed[0], "find child issue") {
		t.Fatalf("want a loud find failure: err=%v failed=%v", err, res.Failed)
	}
	if len(gh.issues) != 1 {
		t.Fatalf("a child was created despite the failed lookup: %d issues", len(gh.issues))
	}
}

// FindSlice uses the parent it is given: a nested child is found through the
// parent's sub-issues without searching for the parent's issue again.
func TestFindSliceUsesTheKnownParent(t *testing.T) {
	gh := newFakeGH()
	parent := gh.seed("no marker: a parent search would miss this issue")
	child := gh.seed(marker("big:slice-1") + "\n\nchild")
	gh.parent[mustAtoi(child.ID)] = mustAtoi(parent.ID)
	gh.searchMisses = true
	got, err := gh.provider().FindSlice(context.Background(), parent, "big:slice-1")
	if err != nil || got == nil || got.ID != child.ID {
		t.Fatalf("FindSlice = %v, %v; want %v", got, err, child)
	}
}
