package specsync

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func epicIn(t *testing.T, gh *fakeGH, labels bool, kinds KindConfig) (*EpicResult, Ref) {
	t.Helper()
	prov := gh.provider()
	prov.Kinds = kinds
	res, err := Epic(context.Background(), EpicOptions{
		OpenSpecDir:      t.TempDir(),
		Title:            "Q3 auth rework",
		Repo:             "o/r",
		Labels:           labels,
		EpicProvider:     prov,
		ChildProviderFor: func(string) WorkProvider { return gh.provider() },
	})
	if err != nil {
		t.Fatalf("Epic: %v", err)
	}
	return res, res.Ref
}

func spinoffIn(t *testing.T, gh *fakeGH, kind string, labels bool) Ref {
	t.Helper()
	root := changeDir(t, "parent-change", "- [ ] 1.1 found a bug in X\n")
	res, err := Spinoff(context.Background(), SpinoffOptions{OpenSpecDir: root, Parent: "parent-change", TaskIndex: 1, Kind: kind})
	if err != nil {
		t.Fatalf("Spinoff: %v", err)
	}
	return syncChange(t, gh, root, res.ChildSlug, labels)
}

// untyped is a provider without the KindTyper capability: it ignores Kind.
type untyped struct{ WorkProvider }

func (u untyped) Push(ctx context.Context, item WorkItem, existing *Ref) (Ref, error) {
	item.Kind = ""
	return u.WorkProvider.Push(ctx, item, existing)
}

func (f *fakeGH) typeOf(ref Ref) string {
	for n, iss := range f.issues {
		if f.url(n) == ref.URL {
			return iss.issueType
		}
	}
	return ""
}

// The proposal's table: the type when the repo offers it, the kind label only
// with -labels and without the type, for epic and spin-off creation.
func TestNewIssueTypeAndKindLabelTable(t *testing.T) {
	type create func(t *testing.T, gh *fakeGH, labels bool) Ref
	epic := func(t *testing.T, gh *fakeGH, labels bool) Ref {
		_, ref := epicIn(t, gh, labels, KindConfig{})
		return ref
	}
	spin := func(kind string) create {
		return func(t *testing.T, gh *fakeGH, labels bool) Ref { return spinoffIn(t, gh, kind, labels) }
	}
	cases := []struct {
		name       string
		create     create
		offered    []string
		labels     bool
		wantType   string
		wantLabels string // managed and kind labels on the issue
	}{
		{"epic, type offered", epic, []string{"Task", "Bug", "Epic"}, false, "Epic", ""},
		{"epic, type offered, -labels", epic, []string{"Task", "Bug", "Epic"}, true, "Epic", "specsync"},
		{"epic, no type", epic, []string{"Task", "Bug"}, false, "", ""},
		{"epic, no type, -labels", epic, []string{"Task", "Bug"}, true, "", "specsync,type:epic"},
		{"epic, no substitute for Epic", epic, []string{"Task", "Bug", "Feature"}, true, "", "specsync,type:epic"},
		{"epic, repo without types", epic, nil, false, "", ""},
		{"bug, type offered", spin("bug"), []string{"Task", "Bug"}, false, "Bug", ""},
		{"bug, type offered, -labels", spin("bug"), []string{"Task", "Bug"}, true, "Bug", "specsync,stage:active"},
		{"bug, no type", spin("bug"), []string{"Task"}, false, "", ""},
		{"bug, no type, -labels", spin("bug"), []string{"Task"}, true, "", "kind:bug,specsync,stage:active"},
		{"task, type offered", spin("task"), []string{"task"}, false, "task", ""},
		{"followup maps to Task", spin("followup"), []string{"Task"}, false, "Task", ""},
		{"followup, no type, -labels", spin("followup"), nil, true, "", "kind:followup,specsync,stage:active"},
		{"no kind, no type", spin(""), []string{"Task", "Bug"}, false, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gh := newFakeGH()
			gh.issueTypes = c.offered
			ref := c.create(t, gh, c.labels)
			if got := gh.typeOf(ref); got != c.wantType {
				t.Errorf("type = %q, want %q", got, c.wantType)
			}
			var got []string
			for _, l := range gh.labelsOf(ref) {
				if managedLabel(l) || strings.HasPrefix(l, "kind:") || strings.HasPrefix(l, "type:") {
					got = append(got, l)
				}
			}
			if strings.Join(got, ",") != c.wantLabels {
				t.Errorf("labels = %v, want %q", got, c.wantLabels)
			}
		})
	}
}

// A per-repo override maps epic to the team's own type; none turns types off.
func TestKindTypeOverride(t *testing.T) {
	gh := newFakeGH()
	gh.issueTypes = []string{"Task", "Bug", "Feature"}
	res, ref := epicIn(t, gh, false, KindConfig{Types: map[string]string{KindEpic: "Feature"}})
	if got := gh.typeOf(ref); got != "Feature" || res.Type != "Feature" {
		t.Fatalf("type = %q (reported %q), want Feature", got, res.Type)
	}

	gh = newFakeGH()
	gh.issueTypes = []string{"Epic"}
	_, ref = epicIn(t, gh, true, KindConfig{NoTypes: true, Labels: map[string]string{KindEpic: "epic"}})
	if got := gh.typeOf(ref); got != "" {
		t.Fatalf("issue_types: none set type %q", got)
	}
	if got := strings.Join(gh.labelsOf(ref), ","); got != "epic,specsync" {
		t.Fatalf("labels = %q, want the renamed kind label", got)
	}
	if gh.typeLookups != 0 {
		t.Fatalf("issue_types: none still looked up types %d times", gh.typeLookups)
	}
}

// A disabled type is not offered.
func TestDisabledTypeIsNotSet(t *testing.T) {
	gh := newFakeGH()
	gh.disabledTypes = []string{"Epic"}
	if _, ref := epicIn(t, gh, false, KindConfig{}); gh.typeOf(ref) != "" {
		t.Fatalf("a disabled Epic type was set")
	}
}

// A refused type is one notice; the sync goes on, and the kind label is added
// instead only with -labels.
func TestRefusedTypeIsANoticeNotAFailure(t *testing.T) {
	for _, labels := range []bool{false, true} {
		gh := newFakeGH()
		gh.issueTypes = []string{"Bug"}
		gh.failSetType = true
		ref := spinoffIn(t, gh, "bug", labels)
		if got := strings.Count(gh.notices.String(), "specsync: notice:"); got != 1 || !strings.Contains(gh.notices.String(), "could not set issue type Bug") {
			t.Fatalf("labels=%v: want one notice: %q", labels, gh.notices.String())
		}
		hasKind := strings.Contains(strings.Join(gh.labelsOf(ref), ","), "kind:bug")
		if hasKind != labels {
			t.Fatalf("labels=%v: kind:bug on the issue = %v", labels, hasKind)
		}
	}
}

// A failed lookup means no types for the run: one notice, one query, and
// the sync goes on.
func TestFailedTypeLookupIsCachedAndNoticedOnce(t *testing.T) {
	gh := newFakeGH()
	gh.failTypeLookup = true
	prov := gh.provider()
	for _, slug := range []string{"a", "b"} {
		if _, err := prov.Push(context.Background(), WorkItem{Slug: slug, Title: slug, Body: "b", Kind: KindBug}, nil); err != nil {
			t.Fatalf("Push %s: %v", slug, err)
		}
	}
	if gh.typeLookups != 1 {
		t.Fatalf("type lookups = %d, want 1 per run", gh.typeLookups)
	}
	if got := strings.Count(gh.notices.String(), "issue types unavailable"); got != 1 {
		t.Fatalf("notices = %q, want one", gh.notices.String())
	}
	if len(gh.typesSet) != 0 {
		t.Fatalf("types set after a failed lookup: %v", gh.typesSet)
	}
}

// Types go on new issues only: an existing issue is neither typed nor looked
// up, and an existing epic reports no type.
func TestExistingIssueIsNotTyped(t *testing.T) {
	gh := newFakeGH()
	gh.issueTypes = []string{"Bug", "Epic"}
	ref := gh.seed(marker("a") + "\n\nold")
	if _, err := gh.provider().Push(context.Background(), WorkItem{Slug: "a", Title: "a", Body: "b", Kind: KindBug}, &ref); err != nil {
		t.Fatalf("Push: %v", err)
	}
	gh.seed(marker("epic:q3-auth-rework") + "\n\nepic")
	res, _ := epicIn(t, gh, true, KindConfig{})
	if res.Created || res.Type != "" {
		t.Fatalf("existing epic reported %+v", res)
	}
	if len(gh.typesSet) != 0 || gh.typeLookups != 0 {
		t.Fatalf("existing issues typed %v (%d lookups)", gh.typesSet, gh.typeLookups)
	}
}

// A provider without types keeps the epic's kind label under -labels.
func TestProviderWithoutTypesKeepsTheLabel(t *testing.T) {
	gh := newFakeGH()
	gh.issueTypes = []string{"Epic"}
	plain := untyped{gh.provider()}
	res, err := Epic(context.Background(), EpicOptions{
		OpenSpecDir: t.TempDir(), Title: "Q3 auth rework", Repo: "o/r", Labels: true,
		EpicProvider: plain, ChildProviderFor: func(string) WorkProvider { return plain },
	})
	if err != nil {
		t.Fatalf("Epic: %v", err)
	}
	if strings.Join(res.Labels, ",") != "specsync,type:epic" || res.Type != "" {
		t.Fatalf("labels %v type %q", res.Labels, res.Type)
	}
}

// Spinoff -kind is recorded in the child's committed config and reaches the
// work item; an unknown or epic kind is refused.
func TestSpinoffRecordsKind(t *testing.T) {
	root := changeDir(t, "parent-change", "- [ ] 1.1 found a bug in X\n")
	res, err := Spinoff(context.Background(), SpinoffOptions{OpenSpecDir: root, Parent: "parent-change", TaskIndex: 1, Kind: "Bug"})
	if err != nil {
		t.Fatalf("Spinoff: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(res.ChildDir, ChangeConfigPath))
	if string(data) != "kind: bug\n" {
		t.Fatalf("specsync.yml = %q", data)
	}
	c, err := LoadChangeBySlug(root, res.ChildSlug)
	if err != nil {
		t.Fatal(err)
	}
	if got := WorkItemFor(*c, false).Kind; got != KindBug {
		t.Fatalf("work item kind = %q", got)
	}
	if err := WriteChangeTargets(res.ChildDir, []string{"github:o/r"}); err != nil {
		t.Fatal(err)
	}
	if got, err := ChangeKind(res.ChildDir); got != KindBug || err != nil {
		t.Fatalf("writing targets lost the kind: %q %v", got, err)
	}
	mustWrite(t, filepath.Join(res.ChildDir, ChangeConfigPath), "kind: bug  # crash on empty input\n")
	if got, err := ChangeKind(res.ChildDir); got != KindBug || err != nil {
		t.Fatalf("a trailing comment broke the kind: %q %v", got, err)
	}
	for _, bad := range []string{"kind: epic\n", "kind: story # ours\n"} {
		mustWrite(t, filepath.Join(res.ChildDir, ChangeConfigPath), bad)
		if got, err := ChangeKind(res.ChildDir); got != "" || err == nil {
			t.Fatalf("%q read as %q, err %v; want none with an error", bad, got, err)
		}
		v := ValidateChanges(root)
		if v.Total == 0 || v.Issues[0].Field != ChangeConfigPath {
			t.Fatalf("%q: validate did not report it: %+v", bad, v.Issues)
		}
	}
	for _, bad := range []string{"epic", "story"} {
		if _, err := Spinoff(context.Background(), SpinoffOptions{OpenSpecDir: root, Parent: "parent-change", Text: "x " + bad, Kind: bad}); err == nil {
			t.Fatalf("-kind %s accepted", bad)
		}
	}
}

// The read predicate: an epic by type, legacy label or marker.
func TestEpicPredicate(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		labels    []string
		issueType string
		typeView  bool // gh rejects the issueType field
		kinds     KindConfig
		want      bool
	}{
		{name: "type only", body: "plain", issueType: "Epic", want: true},
		{name: "type, case differs", body: "plain", issueType: "epic", want: true},
		{name: "label only", body: "plain", labels: []string{"type:epic"}, want: true},
		{name: "marker only", body: marker("epic:q3") + "\n\nx", want: true},
		{name: "none", body: "plain", want: false},
		{name: "other type", body: "plain", issueType: "Feature", want: false},
		{name: "overridden type", body: "plain", issueType: "Feature", kinds: KindConfig{Types: map[string]string{KindEpic: "Feature"}}, want: true},
		{name: "types off", body: "plain", issueType: "Epic", kinds: KindConfig{NoTypes: true}, want: false},
		{name: "renamed label still reads type:epic", body: "plain", labels: []string{"type:epic"}, kinds: KindConfig{Labels: map[string]string{KindEpic: "epic"}}, want: true},
		{name: "gh without issueType", body: "plain", typeView: true, want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gh := newFakeGH()
			gh.failTypeView = c.typeView
			ref := gh.seed(c.body, c.labels...)
			gh.issues[1].issueType = c.issueType
			r := &epicReader{run: gh.run, kinds: c.kinds}
			got, err := r.isEpic(context.Background(), "o/r", ref.ID)
			if err != nil {
				t.Fatalf("isEpic: %v", err)
			}
			if got != c.want {
				t.Fatalf("isEpic = %v, want %v", got, c.want)
			}
		})
	}
}

func TestKindConfigParse(t *testing.T) {
	w, issues := ParseWays([]byte("issue_types:\n  epic: Feature\n  bug: none\nkind_labels:\n  bug: defect\n"))
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	if w.Kinds.TypeFor(KindEpic) != "Feature" || w.Kinds.TypeFor(KindBug) != "" || w.Kinds.TypeFor(KindTask) != "Task" {
		t.Fatalf("types: %+v", w.Kinds)
	}
	if w.Kinds.LabelFor(KindBug) != "defect" || w.Kinds.LabelFor(KindEpic) != "type:epic" {
		t.Fatalf("labels: %+v", w.Kinds)
	}
	if w, _ := ParseWays([]byte("issue_types: none\n")); !w.Kinds.NoTypes || w.Kinds.TypeFor(KindEpic) != "" {
		t.Fatalf("none: %+v", w.Kinds)
	}
	for _, bad := range []string{"issue_types:\n  story: Story\n", "issue_types: yes\n", "kind_labels: x\n"} {
		if _, issues := ParseWays([]byte(bad)); len(issues) == 0 {
			t.Fatalf("%q: no issue reported", bad)
		}
	}
}

// An older gh rejects the issueType field: one failing read per run, then
// labels and body only; with types off the field is never asked for.
func TestEpicReaderAsksOldGHForTheTypeOnce(t *testing.T) {
	gh := newFakeGH()
	gh.failTypeView = true
	var refs []Ref
	for i := 0; i < 3; i++ {
		refs = append(refs, gh.seed("plain"))
	}
	refs = append(refs, gh.seed(marker("epic:q3")+"\n\nx"))
	r := &epicReader{run: gh.run}
	for i, ref := range refs {
		got, err := r.isEpic(context.Background(), "o/r", ref.ID)
		if err != nil || got != (i == 3) {
			t.Fatalf("issue %s: isEpic = %v, %v", ref.ID, got, err)
		}
	}
	if gh.typeViewFails != 1 {
		t.Fatalf("issueType rejected %d times, want once per run", gh.typeViewFails)
	}
	off := &epicReader{run: gh.run, kinds: KindConfig{NoTypes: true}}
	if _, err := off.isEpic(context.Background(), "o/r", refs[0].ID); err != nil || gh.typeViewFails != 1 {
		t.Fatalf("types off still asked for issueType: %v", err)
	}
}

// A refused type is not reported as set; with -labels the epic reports the
// kind label it got instead.
func TestEpicReportsOnlyTheTypeItSet(t *testing.T) {
	for _, labels := range []bool{false, true} {
		gh := newFakeGH()
		gh.issueTypes = []string{"Epic"}
		gh.failSetType = true
		res, _ := epicIn(t, gh, labels, KindConfig{})
		if res.Type != "" {
			t.Fatalf("labels=%v: reported type %q after a refusal", labels, res.Type)
		}
		want := ""
		if labels {
			want = "specsync,type:epic"
		}
		if got := strings.Join(res.Labels, ","); got != want {
			t.Fatalf("labels=%v: reported labels %q, want %q", labels, got, want)
		}
	}
	gh := newFakeGH()
	gh.issueTypes = []string{"Epic"}
	if res, _ := epicIn(t, gh, true, KindConfig{}); res.Type != "Epic" || strings.Join(res.Labels, ",") != "specsync" {
		t.Fatalf("set type reported as %q, labels %v", res.Type, res.Labels)
	}
}

// A provider without types uses the configured epic label, the one the read
// side looks for.
func TestProviderWithoutTypesUsesTheConfiguredEpicLabel(t *testing.T) {
	gh := newFakeGH()
	plain := untyped{gh.provider()}
	kinds := KindConfig{Labels: map[string]string{KindEpic: "epic"}}
	res, err := Epic(context.Background(), EpicOptions{
		OpenSpecDir: t.TempDir(), Title: "Q3 auth rework", Repo: "o/r", Labels: true, Kinds: kinds,
		EpicProvider: plain, ChildProviderFor: func(string) WorkProvider { return plain },
	})
	if err != nil {
		t.Fatalf("Epic: %v", err)
	}
	if got := strings.Join(gh.labelsOf(res.Ref), ","); got != "epic,specsync" {
		t.Fatalf("labels = %q", got)
	}
	if !kinds.IsKind(KindEpic, "", gh.labelsOf(res.Ref), "") {
		t.Fatalf("the read side does not recognise the label written")
	}
}
