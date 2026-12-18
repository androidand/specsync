package specsync

import (
	"context"
	"errors"
	"fmt"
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
	linkErr error // a transient failure, when set
	readErr error // a ParentIssue failure, when set
	links   int
}

func newNestingEpicProvider(repo string) *nestingEpicProvider {
	return &nestingEpicProvider{fakeEpicProvider: newFakeEpicProvider(repo), parents: map[string]string{}}
}

func (p *nestingEpicProvider) LinkSubIssue(_ context.Context, parent, child Ref) error {
	if p.refuse {
		return fmt.Errorf("%w: sub-issue limit reached", ErrNestRefused)
	}
	if p.linkErr != nil {
		return p.linkErr
	}
	p.links++
	p.parents[child.URL] = parent.URL
	return nil
}

func (p *nestingEpicProvider) IsSubIssue(_ context.Context, parent, child Ref) (bool, error) {
	return p.parents[child.URL] == parent.URL, nil
}

func (p *nestingEpicProvider) ParentIssue(_ context.Context, child Ref) (string, error) {
	if p.readErr != nil {
		return "", p.readErr
	}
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
	if body := p.issues[res.Ref.ID].body; !strings.Contains(body, "## Related") || !strings.Contains(body, "issues/12") {
		t.Errorf("the epic must list a refused child under Related:\n%s", body)
	}
}

func TestEpic_TransientNestErrorIsReportedNotTurnedIntoABacklink(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Child", "child body", nil)
	p.seed("14", "Other child", "other body", nil)
	p.linkErr = errors.New("API rate limit exceeded")

	res, err := Epic(context.Background(), epicSubIssueOpts(t, p, "org/app#12"))
	if err == nil || !strings.Contains(err.Error(), "issues/12") || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("a transient failure must be reported for the child: %v", err)
	}
	if res == nil || res.Children[0].Fallback != "" || res.Children[0].SubIssue != "" {
		t.Fatalf("the child is neither attached nor fallen back: %+v", res)
	}
	if body := p.issues["12"].body; body != "child body" {
		t.Errorf("no backlink on a transient failure:\n%s", body)
	}
	if body := p.issues[res.Ref.ID].body; strings.Contains(body, "## Related") {
		t.Errorf("the epic must not list a child that only failed for now:\n%s", body)
	}
}

func TestEpic_ParentURLComparedIgnoringCase(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Child", "child body", nil)
	opts := epicSubIssueOpts(t, p, "org/app#12")
	first, err := Epic(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	p.parents["https://github.com/org/app/issues/12"] = strings.Replace(first.Ref.URL, "org/app", "Org/App", 1)
	res, err := Epic(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Children[0].SubIssue != "already attached" || p.links != 1 {
		t.Errorf("the same epic in other case is this epic: %+v, links %d", res.Children[0], p.links)
	}
}

func TestEpic_DryRunReadsParents(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Attached", "a", nil)
	p.seed("14", "Elsewhere", "b", nil)
	p.seed("16", "New", "c", nil)
	opts := epicSubIssueOpts(t, p, "org/app#12")
	if _, err := Epic(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	p.parents["https://github.com/org/app/issues/14"] = "https://github.com/org/app/issues/5"
	opts.Children = []string{"org/app#12", "org/app#14", "org/app#16"}
	opts.DryRun = true
	res, err := Epic(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{res.Children[0].SubIssue, res.Children[1].Fallback, res.Children[2].SubIssue}
	if got[0] != "already attached" || !strings.Contains(got[1], "issues/5") || got[2] != "would attach" || p.links != 1 {
		t.Errorf("dry run = %q, links %d", got, p.links)
	}
}

func TestEpic_FallbackSlugChildStaysReachableAfterItsOwnSync(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.refuse = true
	opts := epicSubIssueOpts(t, p, "child-part")
	cdir := filepath.Join(opts.OpenSpecDir, "changes", "child-part")
	mustWrite(t, filepath.Join(cdir, "proposal.md"), "# Child part\n\nbody\n")
	mustWrite(t, filepath.Join(cdir, "tasks.md"), "- [ ] task\n")

	res, err := Epic(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	child := res.Children[0].Ref
	if _, err := Sync(context.Background(), Options{OpenSpecDir: opts.OpenSpecDir, Provider: p, Slug: "child-part"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.issues[child.ID].body, res.Ref.URL) {
		t.Log("the child's own sync kept its backlink")
	}
	if body := p.issues[res.Ref.ID].body; !strings.Contains(body, child.URL) {
		t.Errorf("the epic must still list the fallback child after the child's sync:\n%s", body)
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

func TestAddRelatedSection(t *testing.T) {
	epic := Ref{Provider: "github:org/app", ID: "1", URL: "https://github.com/org/app/issues/1"}
	cases := []struct{ name, body, want string }{
		{"heading at body start", "## Related\n\n- [org/app#3](https://github.com/org/app/issues/3)\n",
			"## Related\n\n- [org/app#3](https://github.com/org/app/issues/3)\n- [org/app#1](https://github.com/org/app/issues/1)\n"},
		{"CRLF and loose spacing", "body\r\n\r\n##  Related \r\n\r\n- x\r\n\r\n- y\r\n\r\n## Notes\r\nn",
			"body\n\n##  Related \n\n- x\n\n- y\n- [org/app#1](https://github.com/org/app/issues/1)\n\n## Notes\nn"},
		{"owner/repo#N entry is the same issue", "body\n\n## Related\n\n- org/app#1\n", "body\n\n## Related\n\n- org/app#1\n"},
		{"org/app#12 is not org/app#1", "b\n\n## Related\n\n- org/app#12",
			"b\n\n## Related\n\n- org/app#12\n- [org/app#1](https://github.com/org/app/issues/1)"},
		{"no section", "body\n", "body\n\n## Related\n\n- [org/app#1](https://github.com/org/app/issues/1)\n"},
	}
	for _, tc := range cases {
		if got := AddRelatedSection(tc.body, []Ref{epic}); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestGitHubLinkSubIssueWrapsOnlyRefusals(t *testing.T) {
	for _, tc := range []struct {
		msg     string
		refused bool
	}{
		{"Parent cannot have more than 100 sub-issues", true},
		{"Sub-issue may only have one parent", true},
		{"Cross-organization sub-issues are not supported", true},
		{"API rate limit exceeded for user", false},
		{"dial tcp: connection refused", false},
		{"Resource not accessible by integration", false},
	} {
		fake := func(_ context.Context, args ...string) (string, error) {
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "addSubIssue") {
				return `{"errors":[{"message":"` + tc.msg + `"}]}`, nil
			}
			return `{"data":{"repository":{"issue":{"id":"I_x"}}}}`, nil
		}
		p := NewGitHubProviderFuncWithRepo("acme/app", fake)
		err := p.LinkSubIssue(context.Background(), Ref{URL: "https://github.com/acme/app/issues/1"}, Ref{URL: "https://github.com/acme/app/issues/2"})
		if got := errors.Is(err, ErrNestRefused); got != tc.refused {
			t.Errorf("%q: refused = %v, want %v (%v)", tc.msg, got, tc.refused, err)
		}
	}
	fake := func(_ context.Context, args ...string) (string, error) {
		return "", errors.New("could not resolve node id")
	}
	err := NewGitHubProviderFuncWithRepo("acme/app", fake).LinkSubIssue(context.Background(), Ref{URL: "https://github.com/acme/app/issues/1"}, Ref{URL: "https://github.com/acme/app/issues/2"})
	if err == nil || errors.Is(err, ErrNestRefused) {
		t.Errorf("a node id failure is transient: %v", err)
	}
}

func TestBuildTopology_NonEpicParentFallsBackToRelated(t *testing.T) {
	const epicURL = "https://github.com/acme/planning/issues/88"
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "changes", "child-part", "proposal.md"), "# Child part\n")
	mustWrite(t, filepath.Join(root, "changes", "child-part", "links.md"), "- "+epicURL+"\n")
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
			case strings.Contains(joined, "parent { url }"):
				return `{"data":{"repository":{"i7":{"parent":{"url":"https://github.com/acme/portal/issues/3"}}}}}`, nil
			case strings.Contains(joined, "88") && strings.Contains(joined, "--json labels,body"):
				return `{"body":"<!-- specsync:change=epic:q3 -->\n\nx","labels":[]}`, nil
			case strings.Contains(joined, "--json labels,body"):
				return `{"body":"<!-- specsync:change=change-x -->","labels":[]}`, nil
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
	if len(topo.Changes) != 1 || topo.Changes[0].Epic != epicURL || strings.Contains(strings.Join(topo.Status, "\n"), "gh unavailable") {
		t.Fatalf("epic = %q status %v, want the Related epic %s", topo.Changes[0].Epic, topo.Status, epicURL)
	}
}

func TestBuildTopology_ServerWithoutParentFieldFallsBackQuietly(t *testing.T) {
	const epicURL = "https://github.com/acme/planning/issues/88"
	for _, tc := range []struct {
		name, answer string
		down         bool
	}{
		{"no parent field", `{"errors":[{"message":"Field 'parent' doesn't exist on type 'Issue'"}]}`, false},
		{"server error", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWrite(t, filepath.Join(root, "changes", "child-part", "proposal.md"), "# Child part\n")
			mustWrite(t, filepath.Join(root, "changes", "child-part", "links.md"), "- "+epicURL+"\n")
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
					case strings.Contains(joined, "parent { url }"):
						if tc.down {
							return "", errors.New("HTTP 502")
						}
						return tc.answer, nil
					case strings.Contains(joined, "--json labels,body"):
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
			down := strings.Contains(strings.Join(topo.Status, "\n"), "gh unavailable")
			if (topo.Changes[0].Epic == epicURL) == tc.down || down != tc.down {
				t.Fatalf("epic = %q, gh down = %v (want %v): %v", topo.Changes[0].Epic, down, tc.down, topo.Status)
			}
		})
	}
}

func TestEpic_ServerWithoutSubIssuesFallsBackToRelated(t *testing.T) {
	fake := func(_ context.Context, args ...string) (string, error) {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "parent {") {
			return `{"errors":[{"message":"Field 'parent' doesn't exist on type 'Issue'"}]}`, nil
		}
		return "", errors.New("unexpected: " + joined)
	}
	p := NewGitHubProviderFuncWithRepo("acme/app", fake)
	_, err := p.ParentIssue(context.Background(), Ref{URL: "https://github.com/acme/app/issues/2"})
	if !IsMissingField(err) {
		t.Fatalf("a missing parent field is recognised: %v", err)
	}

	n := newNestingEpicProvider("org/app")
	n.seed("12", "Child", "child body", nil)
	n.readErr = err
	res, err := Epic(context.Background(), epicSubIssueOpts(t, n, "org/app#12"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Children[0].Fallback == "" || !strings.Contains(n.issues[res.Ref.ID].body, "issues/12") || !strings.Contains(n.issues["12"].body, res.Ref.URL) {
		t.Errorf("without sub-issues the child is linked through Related: %+v", res.Children[0])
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
			case strings.Contains(joined, "parent { url }"):
				return `{"data":{"repository":{"i7":{"parent":{"url":"` + epicURL + `"}}}}}`, nil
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

func TestEpic_TransientFailureKeepsTheEpicBody(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Child", "child body", nil)
	p.refuse = true
	opts := epicSubIssueOpts(t, p, "org/app#12")
	first, err := Epic(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	p.refuse, p.linkErr = false, errors.New("dial tcp: connection reset")
	if _, err := Epic(context.Background(), opts); err == nil || !strings.Contains(err.Error(), "left as it is") {
		t.Fatalf("the failure and the kept body are reported: %v", err)
	}
	if body := p.issues[first.Ref.ID].body; !strings.Contains(body, "issues/12") {
		t.Errorf("a child listed last run must stay listed after a transient failure:\n%s", body)
	}
}

func TestBuildTopology_UnreadableRelatedLinkIsNotGHDown(t *testing.T) {
	const epicURL = "https://github.com/acme/planning/issues/88"
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "changes", "a-part", "proposal.md"), "# A part\n")
	mustWrite(t, filepath.Join(root, "changes", "a-part", "links.md"), "- https://github.com/acme/secret/issues/5\n")
	mustWrite(t, filepath.Join(root, "changes", "b-part", "proposal.md"), "# B part\n")
	refs := map[string]string{"a-part": "6", "b-part": "7"}
	opts := TopologyOptions{
		OpenSpecDir:      root,
		readCoordination: func(context.Context) (*Coordination, error) { return nil, nil },
		gitWorktreeList:  fakeGitWorktreeList(map[string]string{root: ""}, nil),
		gitRemoteOrigin:  fakeGitRemoteOrigin(map[string]string{root: "acme/portal"}),
		loadRefs: func(dir string) (map[string]Ref, error) {
			id := refs[filepath.Base(dir)]
			return map[string]Ref{"github:acme/portal": {ID: id, URL: "https://github.com/acme/portal/issues/" + id}}, nil
		},
		run: func(_ context.Context, args ...string) (string, error) {
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "parent { url }"):
				return `{"data":{"repository":{"i6":{"parent":null},"i7":{"parent":{"url":"` + epicURL + `"}}}}}`, nil
			case strings.Contains(joined, "acme/secret"):
				return "", errors.New("GraphQL: Could not resolve to a Repository with the name 'acme/secret'.")
			case strings.Contains(joined, "--json labels,body"):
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
	if len(topo.Changes) != 2 || topo.Changes[1].Epic != epicURL || strings.Contains(strings.Join(topo.Status, "\n"), "gh unavailable") {
		t.Fatalf("changes = %+v status %v", topo.Changes, topo.Status)
	}
}

func TestGitHubIssuesByNumberNormalisesNumbersAndKeepsGHErrors(t *testing.T) {
	var query string
	ok := func(_ context.Context, args ...string) (string, error) {
		query = strings.Join(args, " ")
		return `{"data":{"repository":{"i5":{"title":"Five"},"i7":{"title":"Seven"}}}}`, nil
	}
	got, _, err := NewGitHubProviderFuncWithRepo("acme/app", ok).issuesByNumber(context.Background(), "acme/app", []string{"+5", "007", "-3", "x"}, "title")
	if err != nil || len(got) != 2 || got["+5"] == nil || got["007"] == nil {
		t.Fatalf("got %v %v", got, err)
	}
	if strings.Contains(query, "-3") || !strings.Contains(query, "i7: issue(number: 7)") {
		t.Fatalf("query = %s", query)
	}
	badCreds := func(_ context.Context, args ...string) (string, error) {
		return "", &GHError{Args: args, Err: errors.New("exit status 1"), Stdout: `{"message":"Bad credentials"}`, Output: `{"message":"Bad credentials"}`}
	}
	_, _, err = NewGitHubProviderFuncWithRepo("acme/app", badCreds).issuesByNumber(context.Background(), "acme/app", []string{"5"}, "title")
	if err == nil || !strings.Contains(err.Error(), "Bad credentials") {
		t.Fatalf("a gh failure without data or errors keeps gh's own error: %v", err)
	}
}

func TestAddRelatedSectionEndsOnlyAtHeadings(t *testing.T) {
	epic := Ref{Provider: "github:org/app", ID: "1", URL: "https://github.com/org/app/issues/1"}
	body := "b\n\n## Related\n\n- x\n#123 follow-up\n```\n# not a heading\n```\n- y\n\n## Notes\nn"
	want := "b\n\n## Related\n\n- x\n#123 follow-up\n```\n# not a heading\n```\n- y\n- [org/app#1](https://github.com/org/app/issues/1)\n\n## Notes\nn"
	if got := AddRelatedSection(body, []Ref{epic}); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestEpic_DryRunReportsChildItCannotCheck(t *testing.T) {
	p := newNestingEpicProvider("org/app")
	p.seed("12", "Child", "child body", nil)
	p.seed("14", "Other", "other body", nil)
	p.readErr = fmt.Errorf("could not resolve to an Issue")
	opts := epicSubIssueOpts(t, p, "org/app#12", "org/app#14")
	opts.DryRun = true

	res, err := Epic(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "2 child(ren) could not be checked") {
		t.Fatalf("a dry run that could not check children must fail, got %v", err)
	}
	for _, c := range res.Children {
		if c.SubIssue != "" || !strings.Contains(c.CannotCheck, "could not resolve") {
			t.Errorf("child = %+v, want cannot-check and no would-attach", c)
		}
	}
	if got := res.Summary(); got != "0 attachable, 0 already attached, 0 related, 2 cannot check" {
		t.Errorf("summary = %q", got)
	}
}

func TestEpicResult_SummaryCountsWhatWasChecked(t *testing.T) {
	res := &EpicResult{Children: []EpicChildResult{
		{SubIssue: "would attach"}, {SubIssue: "would attach"}, {SubIssue: "already attached"},
		{Fallback: "already a sub-issue of x"}, {CannotCheck: "boom"},
	}}
	if got := res.Summary(); got != "2 attachable, 1 already attached, 1 related, 1 cannot check" {
		t.Errorf("summary = %q", got)
	}
}
