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

func managedOnly(labels []string) []string {
	var out []string
	for _, l := range labels {
		if managedLabel(l) {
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
		{"epic, no opt-in", WorkItem{Labels: []string{"specsync", "type:epic"}}, []string{}},
		{"epic, opt-in", WorkItem{Labels: []string{"specsync", "type:epic"}, ManagedLabels: true}, []string{"specsync", "type:epic"}},
		{"an unmanaged requested label", WorkItem{Labels: []string{"type:docs", "kind:bug"}}, []string{"type:docs"}},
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
		"type:epic": true, "type:slice": true, "kind:bug": true, "kind:task": true, "kind:followup": true,
		"type:docs": false, "type:feature": false, "type:epic-ish": false, "kind:chore": false, "kind:": false, "type:": false,
		"bug": false, "specsync-x": false,
	}
	for name, want := range cases {
		if got := managedLabel(name); got != want {
			t.Errorf("managedLabel(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestLabelDeltaNilLeavesLabelsAndEmptyRemovesManagedOnly(t *testing.T) {
	gh := newFakeGH()
	ref := gh.seed("x", "specsync", "type:epic", "type:docs")
	p := gh.provider()
	add, remove, _, err := p.labelDelta(context.Background(), ref.ID, nil)
	if err != nil || add != nil || remove != nil {
		t.Fatalf("nil desired must change nothing: add=%v remove=%v err=%v", add, remove, err)
	}
	add, remove, _, err = p.labelDelta(context.Background(), ref.ID, []string{})
	sort.Strings(remove)
	if err != nil || len(add) != 0 || strings.Join(remove, ",") != "specsync,type:epic" {
		t.Fatalf("empty desired removes only managed labels: add=%v remove=%v err=%v", add, remove, err)
	}
}

func TestProjectSlicesDryRunShowsLabelsOnlyWithOptIn(t *testing.T) {
	c := Change{Slug: "big", Title: "Big", TasksMarkdown: "## Slice 1: Parser\ncontract: parse\n- [ ] a\n"}
	parent := Ref{Provider: "github:o/r", ID: "1", URL: "https://github.com/o/r/issues/1"}
	gh := newFakeGH()
	off, _ := ProjectSlices(context.Background(), c, parent, gh.provider(), true, false)
	on, _ := ProjectSlices(context.Background(), c, parent, gh.provider(), true, true)
	if len(off.Actions) != 1 || strings.Contains(off.Actions[0], "labels") {
		t.Fatalf("without -labels the preview names no labels: %v", off.Actions)
	}
	if len(on.Actions) != 1 || !strings.HasSuffix(on.Actions[0], "labels specsync, type:slice") {
		t.Fatalf("with -labels the preview names the labels: %v", on.Actions)
	}
}
