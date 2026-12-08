package specsync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nestingEpicProvider is a fakeEpicProvider with native sub-issues.
type nestingEpicProvider struct {
	*fakeEpicProvider
	parents map[string]string // child URL -> parent URL
	refuse  bool
	links   int
}

func newNestingEpicProvider(repo string) *nestingEpicProvider {
	return &nestingEpicProvider{fakeEpicProvider: newFakeEpicProvider(repo), parents: map[string]string{}}
}

func (p *nestingEpicProvider) LinkSubIssue(_ context.Context, parent, child Ref) error {
	if p.refuse {
		return errors.New("sub-issue limit reached")
	}
	p.links++
	p.parents[child.URL] = parent.URL
	return nil
}

func (p *nestingEpicProvider) IsSubIssue(_ context.Context, parent, child Ref) (bool, error) {
	return p.parents[child.URL] == parent.URL, nil
}

func (p *nestingEpicProvider) ParentIssue(_ context.Context, child Ref) (string, error) {
	return p.parents[child.URL], nil
}

func epicSubIssueOpts(t *testing.T, p *nestingEpicProvider, children ...string) EpicOptions {
	t.Helper()
	openspecDir := filepath.Join(t.TempDir(), "openspec")
	if err := os.MkdirAll(openspecDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return EpicOptions{
		OpenSpecDir:      openspecDir,
		Title:            "Widgets",
		Repo:             "org/app",
		Children:         children,
		EpicProvider:     p,
		ChildProviderFor: func(string) WorkProvider { return p },
	}
}

func TestEpic_AttachesChildrenAsSubIssues(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Child", "child body\n\n## Related\n\n- [org/app#3](https://github.com/org/app/issues/3)\n", nil)
	opts := epicSubIssueOpts(t, p, "org/app#12")

	res, err := Epic(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	child := "https://github.com/org/app/issues/12"
	if p.parents[child] != res.Ref.URL || res.Children[0].SubIssue != "attached" {
		t.Fatalf("child not attached: parents=%v result=%+v", p.parents, res.Children[0])
	}
	epicBody := p.issues[res.Ref.ID].body
	if strings.Contains(epicBody, "## Related") || !strings.Contains(epicBody, "as sub-issues") {
		t.Errorf("epic body must not list children under Related:\n%s", epicBody)
	}
	if got := p.issues["12"].body; got != "child body\n\n## Related\n\n- [org/app#3](https://github.com/org/app/issues/3)\n" {
		t.Errorf("an attached child's body must be left alone:\n%s", got)
	}

	// A second run finds the child nested and makes no attach call.
	res, err = Epic(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if p.links != 1 || res.Children[0].SubIssue != "already attached" {
		t.Errorf("links = %d, result = %+v; want no second attach", p.links, res.Children[0])
	}
}

func TestEpic_NeverReparentsAChild(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Child", "child body\n\n## Related\n\n- [org/app#3](https://github.com/org/app/issues/3)\n", nil)
	other := "https://github.com/org/app/issues/5"
	p.parents["https://github.com/org/app/issues/12"] = other

	res, err := Epic(context.Background(), epicSubIssueOpts(t, p, "org/app#12"))
	if err != nil {
		t.Fatal(err)
	}
	if p.links != 0 || p.parents["https://github.com/org/app/issues/12"] != other {
		t.Fatalf("child was re-parented: links=%d parents=%v", p.links, p.parents)
	}
	c := res.Children[0]
	if c.SubIssue != "" || !strings.Contains(c.Fallback, other) {
		t.Errorf("result must report the other parent: %+v", c)
	}
	body := p.issues["12"].body
	if !strings.Contains(body, "issues/3)") || !strings.Contains(body, res.Ref.URL) {
		t.Errorf("fallback backlink must keep the child's other related links:\n%s", body)
	}
}

func TestEpic_RefusedNestFallsBackToRelated(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Child", "child body", nil)
	p.refuse = true

	res, err := Epic(context.Background(), epicSubIssueOpts(t, p, "org/app#12"))
	if err != nil {
		t.Fatal(err)
	}
	c := res.Children[0]
	if !strings.Contains(c.Fallback, "refused") || !strings.Contains(c.Fallback, "sub-issue limit") {
		t.Errorf("result must report the fallback: %+v", c)
	}
	if body := p.issues["12"].body; !strings.Contains(body, "## Related") || !strings.Contains(body, res.Ref.URL) {
		t.Errorf("refused child must get a Related backlink:\n%s", body)
	}
}

func TestEpic_DryRunListsAttaches(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Child", "child body", nil)
	opts := epicSubIssueOpts(t, p, "org/app#12")
	opts.DryRun = true

	res, err := Epic(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if p.links != 0 || res.Children[0].SubIssue != "would attach" {
		t.Errorf("dry run: links=%d result=%+v", p.links, res.Children[0])
	}
	if p.issues["12"].body != "child body" {
		t.Errorf("dry run edited the child: %q", p.issues["12"].body)
	}
}

func TestPushRelatedEdit_KeepsExistingRelatedEntries(t *testing.T) {
	p := newFakeEpicProvider("org/app")
	p.seed("12", "Child", "body\n\n## Related\n\n- [org/app#3](https://github.com/org/app/issues/3)\n\n## Notes\n\nx", nil)
	epic := Ref{Provider: "github:org/app", ID: "1", URL: "https://github.com/org/app/issues/1"}
	ref := Ref{Provider: "github:org/app", ID: "12", URL: "https://github.com/org/app/issues/12"}
	for range 2 {
		if _, err := PushRelatedEdit(context.Background(), p, ref, "", []Ref{epic}); err != nil {
			t.Fatal(err)
		}
	}
	body := stripLeadingMarker(p.issues["12"].body)
	want := "body\n\n## Related\n\n- [org/app#3](https://github.com/org/app/issues/3)\n- [org/app#1](https://github.com/org/app/issues/1)\n\n## Notes\n\nx"
	if body != want {
		t.Errorf("body =\n%q\nwant\n%q", body, want)
	}
}

func TestBuildTopology_EpicFromNativeParent(t *testing.T) {
	const epicURL = "https://github.com/acme/planning/issues/88"
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "changes", "child-part", "proposal.md"), "# Child part\n")
	opts := TopologyOptions{
		OpenSpecDir:      root,
		readCoordination: func(context.Context) (*Coordination, error) { return nil, nil },
		gitWorktreeList:  fakeGitWorktreeList(map[string]string{root: ""}, nil),
		gitRemoteOrigin:  fakeGitRemoteOrigin(map[string]string{root: "acme/portal"}),
		loadRefs: func(string) (map[string]Ref, error) {
			return map[string]Ref{"github:acme/portal": {ID: "7", URL: "https://github.com/acme/portal/issues/7"}}, nil
		},
		run: func(_ context.Context, args ...string) (string, error) {
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "parent {"):
				return `{"data":{"repository":{"issue":{"parent":{"url":"` + epicURL + `"}}}}}`, nil
			case strings.Contains(joined, "88") && strings.Contains(joined, "--json labels,body"):
				return `{"body":"<!-- specsync:change=epic:q3 -->\n\nx","labels":[]}`, nil
			case strings.Contains(joined, "--json state"):
				return "OPEN", nil
			}
			return "", nil
		},
	}
	topo, err := BuildTopology(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(topo.Changes) != 1 || topo.Changes[0].Epic != epicURL {
		t.Fatalf("epic = %+v, want %s", topo.Changes, epicURL)
	}
}
