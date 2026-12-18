package specsync

import (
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
