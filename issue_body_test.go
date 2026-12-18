package specsync

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestProposalRendersUnfolded(t *testing.T) {
	item := WorkItemFor(Change{Slug: "x", Title: "T", Body: "# T\n\n## Why\n\nBecause.\n", TasksMarkdown: "- [ ] a\n"}, false)
	if strings.Contains(item.Body, "<details>\n<summary>Proposal") {
		t.Fatalf("proposal must not be folded:\n%s", item.Body)
	}
	if !strings.HasPrefix(item.Body, "<!-- specsync:section=proposal -->") || !strings.Contains(item.Body, "## Why\n\nBecause.") {
		t.Fatalf("proposal missing:\n%s", item.Body)
	}
}

func TestSplitBodyReadsUnfoldedAndFoldedProposal(t *testing.T) {
	item := WorkItemFor(Change{Slug: "x", Title: "T", Body: "# T\n\n## Why\n\nBecause.\n", TasksMarkdown: "- [ ] a\n"}, false)
	prop, tasks, _, _, _, _ := splitBody(marker("x")+"\n\n"+item.Body, "T")
	if !strings.Contains(prop, "## Why\n\nBecause.") || strings.Contains(prop, "specsync:") {
		t.Fatalf("proposal = %q", prop)
	}
	if !strings.Contains(tasks, "- [ ] a") || strings.Contains(prop, "Tasks") {
		t.Fatalf("tasks = %q prop = %q", tasks, prop)
	}
	folded := wrapSection("Proposal", "proposal", "## Why\n\nOld.") + "\n\n## Tasks\n\n- [ ] b\n"
	prop, _, _, _, _, _ = splitBody(folded, "T")
	if !strings.Contains(prop, "Old.") {
		t.Fatalf("folded proposal lost: %q", prop)
	}
}

func TestFingerprintIgnoresCheckboxesMarkerAndLineEndings(t *testing.T) {
	a := marker("x") + "\n\n## Tasks\n\n- [ ] one\n- [x] two\n"
	b := "## Tasks\r\n\r\n- [x] one\r\n- [ ] two\r\n"
	if bodyFingerprint(a) != bodyFingerprint(b) {
		t.Fatal("checkbox state, marker and CRLF must not change the fingerprint")
	}
	if bodyFingerprint(a) == bodyFingerprint(a+"\nnew sentence\n") {
		t.Fatal("a text edit must change the fingerprint")
	}
}

type editedBodyProvider struct {
	boardCapturingProvider
	remote string
	pushed int
}

func (p *editedBodyProvider) Get(context.Context, string) (FetchedItem, error) {
	return FetchedItem{ID: "1", Body: p.remote}, nil
}
func (p *editedBodyProvider) Push(context.Context, WorkItem, *Ref) (Ref, error) {
	p.pushed++
	return p.ref, nil
}

func TestSyncStopsWhenTheIssueBodyWasEditedOnGitHub(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "changes", "c1")
	mustWrite(t, filepath.Join(dir, "proposal.md"), "# C1\n\nWhy.\n")
	prov := &editedBodyProvider{boardCapturingProvider: boardCapturingProvider{ref: Ref{Provider: "github", ID: "1", URL: "https://github.com/acme/app/issues/1"}}}
	opts := Options{OpenSpecDir: root, Provider: prov}

	if _, err := Sync(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	written := WorkItemFor(Change{Slug: "c1", Title: "C1", Body: "# C1\n\nWhy.\n"}, false).Body

	prov.remote = marker("c1") + "\n\n" + written
	prov.pushed = 0
	if _, err := Sync(context.Background(), opts); err != nil || prov.pushed != 1 {
		t.Fatalf("unedited body must sync: err=%v pushed=%d", err, prov.pushed)
	}

	prov.remote = marker("c1") + "\n\n" + written + "\nA teammate added this.\n"
	prov.pushed = 0
	res, err := Sync(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if prov.pushed != 0 {
		t.Fatal("edited body must not be overwritten")
	}
	note := res.Items[0].Providers[0].Skipped
	if !strings.Contains(note, "specsync pull -issue 1") {
		t.Fatalf("note = %q", note)
	}

	opts.Force = true
	if _, err := Sync(context.Background(), opts); err != nil || prov.pushed != 1 {
		t.Fatalf("-force must overwrite: err=%v pushed=%d", err, prov.pushed)
	}
}

func TestLinkChangeRefsLinksKnownSlugsOnly(t *testing.T) {
	refs := map[string]string{"other-change": "https://github.com/acme/app/issues/7", "self": "https://github.com/acme/app/issues/1"}
	in := "Out of scope: `other-change`, `unknown-thing` and `self`.\n\n```\n`other-change`\n```\n"
	got := linkChangeRefs(in, "self", refs)
	want := "Out of scope: [`other-change`](https://github.com/acme/app/issues/7)<!-- specsync:ref -->, `unknown-thing` and `self`.\n\n```\n`other-change`\n```\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	if linkChangeRefs(got, "self", refs) != got {
		t.Fatal("linking must be idempotent")
	}
}

func TestQualifyCrossRepoRefs(t *testing.T) {
	in := "See acme/app #12 and acme/app:#13, but `acme/app #14` and plain #15 stay."
	want := "See acme/app#12 and acme/app#13, but `acme/app #14` and plain #15 stay."
	if got := qualifyCrossRepoRefs(in); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestSplitBodyUnlinksChangeRefs(t *testing.T) {
	body := "<!-- specsync:section=proposal -->\n\nSee [`other-change`](https://github.com/acme/app/issues/7)<!-- specsync:ref --> and [docs](https://x.test).\n\n<!-- specsync:end=proposal -->"
	prop, _, _, _, _, _ := splitBody(body, "T")
	if !strings.Contains(prop, "See `other-change` and [docs](https://x.test).") {
		t.Fatalf("prop = %q", prop)
	}
}

func TestLintReferences(t *testing.T) {
	known := map[string]string{"synced": "https://github.com/acme/app/issues/7", "not-synced": ""}
	text := "Needs `synced` and `not-synced`, `plain-code` and acme/app #12.\n\n```\n`not-synced`\n```\n"
	got := LintReferences(text, known)
	if rules(got) != "unlinked-change,cross-repo-ref" {
		t.Fatalf("got %+v", got)
	}
	if got[0].Line != 1 || !strings.Contains(got[0].Message, "not-synced") || got[1].Suggestion != "acme/app#12" {
		t.Fatalf("got %+v", got)
	}
}
