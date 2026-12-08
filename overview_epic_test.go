package specsync

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// subIssueNode renders one sub-issue node as GitHub's GraphQL returns it.
func subIssueNode(repo, n, title, state string) string {
	return `{"number":` + n + `,"url":"https://github.com/` + repo + `/issues/` + n + `","title":"` + title +
		`","state":"` + state + `","body":"","repository":{"nameWithOwner":"` + repo + `"}}`
}

// epicFake is the tracker behind epicTrackerWorkspace; its fields break parts
// of it.
type epicFake struct {
	calls        []string
	requestCalls map[string]int
	subIssuesErr bool
	noSubIssues  bool // the schema has no subIssues field
	bodyErr      bool
	body         string
	checklist    string // the aliased title/state answer for acme/web
}

// epicTrackerWorkspace has clones of acme/api, acme/web, acme/docs, acme/plan
// and acme/other, and an epic acme/plan#1 with no epic label whose children
// are acme/api#12 (a change), acme/web#7 (an open request, no change),
// acme/api#20 (a worktree on feat/20-thing), acme/mobile#3 (no clone) as
// sub-issues, and acme/web#9 on its checklist. acme/plan has a change that
// links the epic, acme/other one that links it only in links.md, and acme/docs
// holds nothing of the epic.
func epicTrackerWorkspace(t *testing.T) (OverviewOptions, *epicFake) {
	t.Helper()
	root := t.TempDir()
	api, web, docs := filepath.Join(root, "api"), filepath.Join(root, "web"), filepath.Join(root, "docs")
	plan, other := filepath.Join(root, "plan"), filepath.Join(root, "other")
	gitRepo(t, api, "https://github.com/acme/api.git")
	gitRepo(t, web, "https://github.com/acme/web.git")
	gitRepo(t, docs, "https://github.com/acme/docs.git")
	gitRepo(t, plan, "https://github.com/acme/plan.git")
	gitRepo(t, other, "https://github.com/acme/other.git")
	writeChange(t, api, "scope-list", "acme/api", "12", "")
	writeChange(t, docs, "write-guide", "acme/docs", "3", "")
	writeChange(t, plan, "plan-notes", "acme/plan", "2", "- https://github.com/acme/plan/issues/1\n")
	writeChange(t, other, "side-quest", "acme/other", "4", "- acme/plan#1\n")
	gitIn2(t, api, "worktree", "add", "-q", "-b", "feat/20-thing", filepath.Join(t.TempDir(), "thing"))

	f := &epicFake{
		requestCalls: map[string]int{},
		body:         "- [x] acme/api#12\n- [ ] acme/web#9\n```\n- [ ] acme/docs#3\n```\n",
		checklist:    `{"data":{"repository":{"i9":{"title":"Docs fix","state":"CLOSED"}}}}`,
	}
	run := func(_ context.Context, args ...string) (string, error) {
		joined := strings.Join(args, " ")
		f.calls = append(f.calls, joined)
		switch {
		case strings.Contains(joined, "subIssues") && f.noSubIssues:
			return `{"errors":[{"message":"Field 'subIssues' doesn't exist on type 'Issue'"}]}`, nil
		case strings.Contains(joined, "subIssues") && f.subIssuesErr:
			return "", errors.New("HTTP 502")
		case strings.Contains(joined, "subIssues") && strings.Contains(joined, "after=c1"):
			return `{"data":{"repository":{"issue":{"subIssues":{"pageInfo":{"hasNextPage":false,"endCursor":"c2"},"nodes":[` +
				subIssueNode("acme/mobile", "3", "Mobile picker", "OPEN") + "," + subIssueNode("acme/api", "20", "Thing", "OPEN") + `]}}}}}`, nil
		case strings.Contains(joined, "subIssues"):
			return `{"data":{"repository":{"issue":{"subIssues":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[` +
				subIssueNode("acme/api", "12", "Scope list", "OPEN") + "," + subIssueNode("acme/web", "7", "Picker UI", "OPEN") + `]}}}}}`, nil
		case strings.Contains(joined, "number,url,title,body"):
			if f.bodyErr {
				return "", errors.New("HTTP 404")
			}
			return `{"number":1,"url":"https://github.com/acme/plan/issues/1","title":"Plan","state":"OPEN","body":` + jsonString(f.body) + `}`, nil
		case strings.Contains(joined, "title state"):
			return f.checklist, nil
		case strings.Contains(joined, "parent { url }"):
			return `{"data":{"repository":{}}}`, nil
		case strings.Contains(joined, "--json state"):
			return "OPEN", nil
		case strings.Contains(joined, "--json labels,body"):
			return `{"body":"","labels":[]}`, nil
		}
		return "", errors.New("unexpected gh call: " + joined)
	}
	requests := map[string]*ChangeRequestSet{
		"acme/web": {Requests: []ChangeRequest{{Number: 50, State: "open", Branch: "picker", Closes: []string{"7"}}}},
	}
	return OverviewOptions{
		Workspace: WorkspaceOptions{Roots: []string{root}},
		Topology: TopologyOptions{
			run: run,
			changeRequests: func(_ context.Context, repo string) (*ChangeRequestSet, error) {
				f.requestCalls[repo]++
				if repo == "acme/mobile" {
					return nil, errors.New("mobile: HTTP 502")
				}
				if set, ok := requests[repo]; ok {
					return set, nil
				}
				return &ChangeRequestSet{}, nil
			},
		},
		Scope: OverviewScope{Epic: "acme/plan#1"},
	}, f
}

func jsonString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

func epicRowsByKey(t *testing.T, ov *Overview) map[string]ChangeTopology {
	t.Helper()
	if len(ov.Epics) != 1 || ov.Epics[0].Epic != "acme/plan#1" {
		t.Fatalf("epics = %+v", ov.Epics)
	}
	rows := map[string]ChangeTopology{}
	for _, r := range ov.Epics[0].Items {
		rows[RowKey(r)] = r
	}
	return rows
}

func (f *epicFake) scanned(repo string) bool {
	for _, c := range f.calls {
		if strings.Contains(c, repo) {
			return true
		}
	}
	return false
}

func TestBuildOverview_EpicListsItsTrackerChildren(t *testing.T) {
	opts, f := epicTrackerWorkspace(t)
	ov, err := BuildOverview(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.NoEpic) != 0 || len(ov.Unlinked) != 0 {
		t.Fatalf("overview = %+v", ov)
	}
	rows := epicRowsByKey(t, ov)
	want := []string{"acme/api#12", "acme/api#20", "acme/mobile#3", "acme/other#4", "acme/plan#2", "acme/web#7", "acme/web#9"}
	if got := keysOf(ov.Epics[0].Items); !reflect.DeepEqual(got, want) {
		t.Fatalf("children = %v, want %v", got, want)
	}
	if r := rows["acme/api#12"]; r.Slug != "scope-list" {
		t.Errorf("a child with a change is its change row: %+v", r)
	}
	if r := rows["acme/api#20"]; r.Branch != "feat/20-thing" || r.Worktree == "" || r.Title != "Thing" {
		t.Errorf("a branch named after the child's number is its row: %+v", r)
	}
	if r := rows["acme/web#7"]; r.PR == nil || r.PR.Number != 50 || r.Title != "Picker UI" || r.TrackerOnly {
		t.Errorf("a child with a request and no change: %+v", r)
	}
	if r := rows["acme/web#9"]; r.Issue.State != "closed" || r.Title != "Docs fix" || r.TrackerOnly {
		t.Errorf("a checklist child: %+v", r)
	}
	mobile := rows["acme/mobile#3"]
	if !mobile.TrackerOnly || !mobile.RequestsUnknown || mobile.Issue.State != "open" {
		t.Errorf("a child with no clone, whose repository errors: %+v", mobile)
	}
	var mobileLines int
	for _, s := range ov.Status {
		if strings.Contains(s, "acme/mobile") {
			mobileLines++
		}
	}
	if mobileLines != 1 || !ov.Incomplete {
		t.Errorf("the failing repository is named once: %v", ov.Status)
	}
	if f.scanned("acme/docs") {
		t.Fatal("a clone that holds nothing of the epic was scanned")
	}
	if f.requestCalls["acme/web"] > 1 || f.requestCalls["acme/mobile"] != 1 {
		t.Errorf("each repository's requests are listed once: %v", f.requestCalls)
	}
}

func TestBuildOverview_EpicUnreadableChecklistIssueOnlyBlanksItsRow(t *testing.T) {
	opts, f := epicTrackerWorkspace(t)
	f.body = "- [ ] acme/web#9\n- [ ] https://github.com/acme/web/issues/11\n- [ ] #5\n"
	f.checklist = `{"data":{"repository":{"i9":{"title":"Docs fix","state":"CLOSED"},"i11":null}},"errors":[{"message":"Could not resolve to an Issue with the number of 11."}]}`
	ov, err := BuildOverview(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	rows := epicRowsByKey(t, ov)
	if r := rows["acme/web#9"]; r.Issue.State != "closed" {
		t.Errorf("a readable issue keeps its state: %+v", r)
	}
	if r, ok := rows["acme/web#11"]; !ok || r.Issue.State != "" {
		t.Errorf("an unreadable issue keeps a row with no state: %+v", r)
	}
	if _, ok := rows["acme/plan#5"]; !ok {
		t.Errorf("a bare #N is in the epic's repository: %v", keysOf(ov.Epics[0].Items))
	}
	if !strings.Contains(strings.Join(ov.Status, "\n"), "acme/web#11 could not be read") {
		t.Errorf("status = %v", ov.Status)
	}
}

func TestBuildOverview_EpicBodyUnreadableKeepsSubIssues(t *testing.T) {
	opts, f := epicTrackerWorkspace(t)
	f.bodyErr = true
	ov, err := BuildOverview(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	rows := epicRowsByKey(t, ov)
	if _, ok := rows["acme/web#7"]; !ok {
		t.Errorf("the sub-issues are kept: %v", keysOf(ov.Epics[0].Items))
	}
	if _, ok := rows["acme/web#9"]; ok {
		t.Error("the checklist is skipped")
	}
	if !strings.Contains(strings.Join(ov.Status, "\n"), "checklist of acme/plan#1 skipped") || f.scanned("acme/docs") {
		t.Errorf("the skip is said and the scan stays narrow: %v", ov.Status)
	}
}

func TestBuildOverview_EpicSubIssuesUnreadableScansEverything(t *testing.T) {
	opts, f := epicTrackerWorkspace(t)
	f.subIssuesErr = true
	ov, err := BuildOverview(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(ov.Status, "\n"), "sub-issues of acme/plan#1 unavailable") || !f.scanned("acme/docs") {
		t.Errorf("falls back to every clone and says why: %v", ov.Status)
	}
}

func TestBuildOverview_EpicOnATrackerWithoutSubIssuesListsTheChecklist(t *testing.T) {
	opts, f := epicTrackerWorkspace(t)
	f.noSubIssues = true
	ov, err := BuildOverview(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	rows := epicRowsByKey(t, ov)
	if _, ok := rows["acme/web#9"]; !ok {
		t.Errorf("the checklist children are listed: %v", keysOf(ov.Epics[0].Items))
	}
	if _, ok := rows["acme/web#7"]; ok {
		t.Error("there are no sub-issues")
	}
	var notes int
	for _, s := range ov.Status {
		if strings.HasPrefix(s, NoSubIssuesNote) {
			notes++
		}
	}
	if notes != 1 || f.scanned("acme/docs") || len(IncompleteReasons([]string{NoSubIssuesNote + "x"})) != 0 {
		t.Errorf("one note that is not a missing source, and a narrow scan: %v", ov.Status)
	}
}

func TestBuildOverview_EpicOfflineKeepsTheLocalScan(t *testing.T) {
	for _, epic := range []string{"#1", "acme/plan#1"} {
		opts, f := epicTrackerWorkspace(t)
		opts.Scope.Epic = epic
		opts.Topology.LocalOnly = epic != "#1"
		if _, err := BuildOverview(context.Background(), opts); err != nil {
			t.Fatal(err)
		}
		for _, c := range f.calls {
			if strings.Contains(c, "subIssues") {
				t.Fatalf("-epic %s (local only %v) read sub-issues: %s", epic, opts.Topology.LocalOnly, c)
			}
		}
	}
}

func TestChecklistChildrenSkipsFencedBlocks(t *testing.T) {
	epic := Ref{Provider: "github:acme/plan", ID: "1", URL: "https://github.com/acme/plan/issues/1"}
	got := checklistChildren("- [ ] acme/a#1\r\n```md\r\n- [ ] acme/b#2\r\n```\r\n* [x] https://github.com/acme/c/issues/3\r\n- [ ] #4\r\n- plain acme/d#5\r\n", epic)
	var keys []string
	for _, r := range got {
		keys = append(keys, refKey(r))
	}
	if want := []string{"acme/a#1", "acme/c#3", "acme/plan#4"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("checklist = %v, want %v", keys, want)
	}
}

func TestGitHubSubIssuesKeepsReadableChildrenAndTheConfiguredKey(t *testing.T) {
	fake := func(context.Context, ...string) (string, error) {
		return `{"data":{"repository":{"issue":{"subIssues":{"pageInfo":{"hasNextPage":false},"nodes":[` +
			subIssueNode("Acme/App", "2", "Two", "OPEN") + `,null,{"number":0}]}}}},` +
			`"errors":[{"message":"Resource not accessible by integration"}]}`, nil
	}
	p := NewGitHubProviderFuncWithRepo("acme/app", fake)
	subs, notes, err := p.SubIssues(context.Background(), Ref{URL: "https://github.com/acme/app/issues/1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Ref.Provider != p.Name() {
		t.Fatalf("subs = %+v, want one keyed %s", subs, p.Name())
	}
	if joined := strings.Join(notes, "\n"); !strings.Contains(joined, "not accessible") || !strings.Contains(joined, "2 sub-issue(s)") {
		t.Fatalf("notes = %v", notes)
	}
}

func TestBuildOverview_EpicChecklistCasingDoesNotBlankRows(t *testing.T) {
	opts, f := epicTrackerWorkspace(t)
	f.body = "- [ ] Acme/Web#9\n- [ ] acme/web#11\n"
	f.checklist = `{"data":{"repository":{"i9":{"title":"Nine","state":"OPEN"},"i11":{"title":"Eleven","state":"OPEN"}}}}`
	ov, err := BuildOverview(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(ov.Status, "\n"), "could not be read") {
		t.Fatalf("status = %v", ov.Status)
	}
	var queries int
	for _, c := range f.calls {
		if strings.Contains(c, "title state") {
			queries++
		}
	}
	if queries != 1 {
		t.Errorf("one query for one repository in two spellings, got %d", queries)
	}
}

func TestGitHubSubIssuesKeepsPagesReadBeforeAFailure(t *testing.T) {
	fake := func(_ context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "after=c1") {
			return "", errors.New("HTTP 502")
		}
		return `{"data":{"repository":{"issue":{"subIssues":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[` +
			subIssueNode("acme/app", "2", "Two", "OPEN") + `]}}}}}`, nil
	}
	subs, notes, err := NewGitHubProviderFuncWithRepo("acme/app", fake).SubIssues(context.Background(), Ref{URL: "https://github.com/acme/app/issues/1"})
	if err != nil || len(subs) != 1 || !strings.Contains(strings.Join(notes, "\n"), "after the first 1") {
		t.Fatalf("subs %+v notes %v err %v", subs, notes, err)
	}
}

func TestMergeListingsKeepsAGoodListing(t *testing.T) {
	good := &ChangeRequestSet{Repo: "acme/web"}
	dst := map[string]*ChangeRequestSet{"acme/web": good}
	mergeListings(dst, map[string]*ChangeRequestSet{"acme/web": nil, "acme/api": nil})
	if dst["acme/web"] != good {
		t.Error("a failed listing replaced a good one")
	}
	if set, ok := dst["acme/api"]; !ok || set != nil {
		t.Error("a failed listing is recorded as failed")
	}
}

func TestBuildTopology_ProviderThatCannotListRequestsCountsAsListed(t *testing.T) {
	opts, _ := localStateFixture(t)
	opts.changeRequests = func(context.Context, string) (*ChangeRequestSet, error) { return nil, nil }
	topo, err := BuildTopology(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if set, ok := topo.requests["acme/portal"]; !ok || set == nil {
		t.Fatalf("requests = %v", topo.requests)
	}
}
