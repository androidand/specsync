package specsync

import (
	"context"
	"strings"
	"testing"
)

type fakeDepAPI struct {
	edges map[string][]Ref // issue key -> blockers
	adds  int
}

func (f *fakeDepAPI) BlockedByRefs(_ context.Context, issue Ref) ([]Ref, error) {
	return f.edges[refKey(issue)], nil
}

func (f *fakeDepAPI) AddBlockedByRef(_ context.Context, issue, blocker Ref) error {
	f.adds++
	if f.edges == nil {
		f.edges = map[string][]Ref{}
	}
	f.edges[refKey(issue)] = append(f.edges[refKey(issue)], blocker)
	return nil
}

func issueRef(repo, id string) Ref {
	return Ref{Provider: "github:" + repo, ID: id, URL: "https://github.com/" + repo + "/issues/" + id}
}

func TestLinkIssuesBlockedByOnce(t *testing.T) {
	api := &fakeDepAPI{}
	a, b := issueRef("acme/app", "1"), issueRef("acme/api", "2")
	opts := IssueLinkOptions{Deps: func(string) IssueDeps { return api }}

	got, err := LinkIssues(context.Background(), opts, a, LinkBlockedBy, b)
	if err != nil || got.Already {
		t.Fatalf("first run: %+v, %v", got, err)
	}
	got, err = LinkIssues(context.Background(), opts, a, LinkBlockedBy, b)
	if err != nil || !got.Already {
		t.Fatalf("second run should be already linked: %+v, %v", got, err)
	}
	if api.adds != 1 {
		t.Fatalf("adds = %d, want 1", api.adds)
	}
}

func TestLinkIssuesBlocksIsInverse(t *testing.T) {
	api := &fakeDepAPI{}
	a, b := issueRef("acme/app", "1"), issueRef("acme/app", "2")
	opts := IssueLinkOptions{Deps: func(string) IssueDeps { return api }}
	if _, err := LinkIssues(context.Background(), opts, a, LinkBlocks, b); err != nil {
		t.Fatal(err)
	}
	if len(api.edges["acme/app#2"]) != 1 || refKey(api.edges["acme/app#2"][0]) != "acme/app#1" {
		t.Fatalf("edges = %v", api.edges)
	}
}

func TestLinkIssuesDryRunWritesNothing(t *testing.T) {
	api := &fakeDepAPI{}
	opts := IssueLinkOptions{DryRun: true, Deps: func(string) IssueDeps { return api }}
	got, err := LinkIssues(context.Background(), opts, issueRef("acme/app", "1"), LinkBlockedBy, issueRef("acme/app", "2"))
	if err != nil || got.Already || api.adds != 0 {
		t.Fatalf("%+v %v adds=%d", got, err, api.adds)
	}
}

func TestLinkIssuesRelatedBothSidesOnce(t *testing.T) {
	prov := map[string]*fakeEpicProvider{"acme/app": newFakeEpicProvider("acme/app"), "acme/api": newFakeEpicProvider("acme/api")}
	prov["acme/app"].issues["1"] = &fakeEpicIssue{title: "A", body: "a body"}
	prov["acme/api"].issues["2"] = &fakeEpicIssue{title: "B", body: "b body"}
	opts := IssueLinkOptions{Provider: func(repo string) WorkProvider { return prov[repo] }}
	a, b := issueRef("acme/app", "1"), issueRef("acme/api", "2")

	got, err := LinkIssues(context.Background(), opts, a, LinkRelated, b)
	if err != nil || got.Already {
		t.Fatalf("first: %+v %v", got, err)
	}
	if !strings.Contains(prov["acme/app"].issues["1"].body, "acme/api#2") || !strings.Contains(prov["acme/api"].issues["2"].body, "acme/app#1") {
		t.Fatalf("bodies: %q / %q", prov["acme/app"].issues["1"].body, prov["acme/api"].issues["2"].body)
	}
	before := prov["acme/app"].issues["1"].body
	got, err = LinkIssues(context.Background(), opts, a, LinkRelated, b)
	if err != nil || !got.Already || prov["acme/app"].issues["1"].body != before {
		t.Fatalf("second: %+v %v", got, err)
	}
}

func TestNativeBlockedBy(t *testing.T) {
	api := &fakeDepAPI{edges: map[string][]Ref{"acme/app#1": {issueRef("acme/api", "2")}}}
	got := NativeBlockedBy(context.Background(), func(string) IssueDeps { return api },
		[]Ref{issueRef("acme/app", "1"), issueRef("acme/app", "3")})
	if len(got) != 1 || got["acme/app#1"][0] != "acme/api#2" {
		t.Fatalf("got %v", got)
	}
}

func TestResolveLinkRef(t *testing.T) {
	dir := t.TempDir()
	r, err := ResolveLinkRef(dir, "acme/app", "acme/api#7")
	if err != nil || refKey(r) != "acme/api#7" {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = ResolveLinkRef(dir, "acme/app", "#3")
	if err != nil || refKey(r) != "acme/app#3" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := ResolveLinkRef(dir, "", "#3"); err == nil {
		t.Fatal("bare #N without repo should fail")
	}
}
