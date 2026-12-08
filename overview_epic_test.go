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

// epicTrackerWorkspace has clones of acme/api, acme/web and acme/docs and an
// epic acme/plan#1, with no clone and no epic label, whose children are
// acme/api#12 (a change), acme/web#7 (an open request, no change),
// acme/mobile#3 (no clone) as sub-issues, and acme/web#9 on its checklist.
func epicTrackerWorkspace(t *testing.T) (OverviewOptions, *[]string) {
	t.Helper()
	root := t.TempDir()
	api, web, docs := filepath.Join(root, "api"), filepath.Join(root, "web"), filepath.Join(root, "docs")
	gitRepo(t, api, "https://github.com/acme/api.git")
	gitRepo(t, web, "https://github.com/acme/web.git")
	gitRepo(t, docs, "https://github.com/acme/docs.git")
	writeChange(t, api, "scope-list", "acme/api", "12", "")
	writeChange(t, docs, "write-guide", "acme/docs", "3", "")

	var calls []string
	run := func(_ context.Context, args ...string) (string, error) {
		joined := strings.Join(args, " ")
		calls = append(calls, joined)
		switch {
		case strings.Contains(joined, "subIssues") && strings.Contains(joined, "after=c1"):
			return `{"data":{"repository":{"issue":{"subIssues":{"pageInfo":{"hasNextPage":false,"endCursor":"c2"},"nodes":[` +
				subIssueNode("acme/mobile", "3", "Mobile picker", "OPEN") + `]}}}}}`, nil
		case strings.Contains(joined, "subIssues"):
			return `{"data":{"repository":{"issue":{"subIssues":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[` +
				subIssueNode("acme/api", "12", "Scope list", "OPEN") + "," + subIssueNode("acme/web", "7", "Picker UI", "OPEN") + `]}}}}}`, nil
		case strings.Contains(joined, "parent {"):
			return `{"data":{"repository":{"issue":{"parent":null}}}}`, nil
		case strings.Contains(joined, "number,url,title,body"):
			return `{"number":1,"url":"https://github.com/acme/plan/issues/1","title":"Plan","state":"OPEN","body":"- [x] acme/api#12\n- [ ] acme/web#9\n"}`, nil
		case strings.Contains(joined, "--json title,state"):
			return `{"title":"Docs fix","state":"CLOSED"}`, nil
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
	}, &calls
}

func TestBuildOverview_EpicListsItsTrackerChildren(t *testing.T) {
	opts, calls := epicTrackerWorkspace(t)
	ov, err := BuildOverview(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Epics) != 1 || ov.Epics[0].Epic != "acme/plan#1" || len(ov.NoEpic) != 0 || len(ov.Unlinked) != 0 {
		t.Fatalf("overview = %+v", ov)
	}
	rows := map[string]ChangeTopology{}
	for _, r := range ov.Epics[0].Items {
		rows[RowKey(r)] = r
	}
	if want := []string{"acme/api#12", "acme/mobile#3", "acme/web#7", "acme/web#9"}; !reflect.DeepEqual(keysOf(ov.Epics[0].Items), want) {
		t.Fatalf("children = %v, want %v", keysOf(ov.Epics[0].Items), want)
	}
	if r := rows["acme/api#12"]; r.Slug != "scope-list" {
		t.Errorf("a child with a change is its change row: %+v", r)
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
	for _, c := range *calls {
		if strings.Contains(c, "acme/docs") {
			t.Fatalf("a clone that holds no child was scanned: %s", c)
		}
	}
}

func TestBuildOverview_EpicWithoutRepoKeepsTheLocalScan(t *testing.T) {
	opts, calls := epicTrackerWorkspace(t)
	opts.Scope.Epic = "#1"
	if _, err := BuildOverview(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	for _, c := range *calls {
		if strings.Contains(c, "subIssues") {
			t.Fatalf("a bare #N names no repository to read sub-issues from: %s", c)
		}
	}
}
