package specsync

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	tests := []struct {
		name  string
		title string
		want  string
	}{
		{
			name:  "normal short title unchanged",
			title: "Add worktree support",
			want:  "add-worktree-support",
		},
		{
			name:  "long title truncated on a word boundary",
			title: "Multi-entity integrations: Create all has no selection UI and company name display is inconsistent across pages",
			want:  "multi-entity-integrations-create-all-has-no",
		},
		{
			name:  "regression case from the report (app#4331, 103 chars)",
			title: `Multi-entity integrations: "Create all" has no selection UI, and company-name display is inconsistent across pages`,
			want:  "multi-entity-integrations-create-all-has-no",
		},
		{
			name:  "first word alone exceeds the cap: hard-truncate rather than empty",
			title: "Supercalifragilisticexpialidocioussupercalifragilisticexpialidocious even more trailing words",
			want:  "supercalifragilisticexpialidocioussupercalifragi",
		},
		{
			name:  "only punctuation returns empty",
			title: "!!! --- ???",
			want:  "",
		},
		{
			name:  "leading and trailing punctuation trimmed",
			title: "--Fix login--",
			want:  "fix-login",
		},
		{
			name:  "consecutive punctuation runs collapse to one hyphen",
			title: "foo   ---___   bar",
			want:  "foo-bar",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := slugify(tt.title)
			if got != tt.want {
				t.Errorf("slugify(%q) = %q, want %q", tt.title, got, tt.want)
			}
			if len(got) > maxSlugLen {
				t.Errorf("slugify(%q) = %q, length %d exceeds maxSlugLen %d", tt.title, got, len(got), maxSlugLen)
			}
		})
	}
}

func TestSlugifyNeverEmitsTrailingOrLeadingHyphen(t *testing.T) {
	titles := []string{
		"a title exactly at the boundary of forty eight characters here",
		"---leading and trailing---",
		"word-boundary-cutoff-should-not-leave-a-trailing-hyphen-behind",
	}
	for _, title := range titles {
		got := slugify(title)
		if got == "" {
			continue
		}
		if got[0] == '-' || got[len(got)-1] == '-' {
			t.Errorf("slugify(%q) = %q has a leading or trailing hyphen", title, got)
		}
	}
}

func TestSlugifyDistinctLongTitlesCanCollideOnTruncation(t *testing.T) {
	a := slugify("Add field forms for the portal onboarding wizard step one only")
	b := slugify("Add field forms for the portal onboarding wizard step one plus extra")
	if a != b {
		t.Skip("these two examples happen not to collide; collision is a known, accepted risk of truncation, not a guaranteed property")
	}
}

func TestCapSlug(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"under cap unchanged", "short-slug", 48, "short-slug"},
		{"exact cap unchanged", "exactly-forty-eight-characters-long-slug-abcdef", 48, "exactly-forty-eight-characters-long-slug-abcdef"},
		{"truncate at word boundary", "one-two-three-four-five-six-seven-eight-nine-ten-eleven", 20, "one-two-three-four"},
		{"single word exceeding cap hard-truncates", "supercalifragilisticexpialidocious", 10, "supercalif"},
		{"truncation landing on a hyphen trims it", "abcde-fghij-klmno", 11, "abcde"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := capSlug(tt.in, tt.max)
			if got != tt.want {
				t.Errorf("capSlug(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
			}
		})
	}
}

func TestSlugifyFoldsDiacritics(t *testing.T) {
	for title, want := range map[string]string{
		"Översikt för företag":   "oversikt-for-foretag",
		"Café crème brûlée":      "cafe-creme-brulee",
		"Søknad om ærlig straße": "soknad-om-aerlig-strasse",
		"Översikt":              "oversikt", // decomposed: o + combining diaeresis
	} {
		if got := slugify(title); got != want {
			t.Errorf("slugify(%q) = %q, want %q", title, got, want)
		}
	}
	if got := unfoldedSlug("Översikt för företag"); got != "versikt-f-r-f-retag" {
		t.Errorf("unfoldedSlug = %q, want the slug made before folding", got)
	}
}

func TestGetReadsTheIssueType(t *testing.T) {
	issue := fakeIssue{Number: 3, URL: "https://github.com/o/r/issues/3", Title: "Crash", State: "open", IssueType: map[string]string{"name": "Bug"}}
	var calls [][]string
	item, err := ReadIssue(context.Background(), NewGitHubProviderFuncWithRepo("o/r", ghRunner(issue, &calls)), "3")
	if err != nil || item.Type != "Bug" || IssueBranchType(item) != "fix" {
		t.Fatalf("item = %+v, %v", item, err)
	}
	if len(calls) != 1 || !strings.Contains(strings.Join(calls[0], " "), "issueType") {
		t.Fatalf("the type comes from the one issue read: %v", calls)
	}
}

func TestGetFallsBackWhenGhDoesNotKnowIssueTypes(t *testing.T) {
	for _, msg := range []string{
		"gh issue view 3\nUnknown JSON field: \"issueType\"",                                    // an old gh
		"GraphQL: Field 'issueType' doesn't exist on type 'Issue' (repository.issue.issueType)", // an old GHES
	} {
		var calls [][]string
		prov := NewGitHubProviderFuncWithRepo("o/r", func(_ context.Context, args ...string) (string, error) {
			calls = append(calls, args)
			if strings.Contains(strings.Join(args, " "), "issueType") {
				return "", fmt.Errorf("%s", msg)
			}
			return `{"number":3,"url":"u","title":"Crash","state":"OPEN","labels":[{"name":"bug"}]}`, nil
		})
		item, err := ReadIssue(context.Background(), prov, "3")
		if err != nil || item.Title != "Crash" || len(calls) != 2 {
			t.Fatalf("%s: item = %+v, %v, calls %v", msg, item, err, calls)
		}
	}
}

func TestPullReusesTheOldLinkedFolderEvenWhenTheFoldedOneExists(t *testing.T) {
	dir := t.TempDir()
	issue := fakeIssue{Number: 5, URL: "https://github.com/o/r/issues/5", Title: "Översikt", State: "open", Body: "x\n"}
	if err := saveRef(filepath.Join(dir, "changes", "versikt"), "github", Ref{Provider: "github", ID: "5", URL: issue.URL}); err != nil {
		t.Fatal(err)
	}
	if err := saveRef(filepath.Join(dir, "changes", "oversikt"), "github", Ref{Provider: "github", ID: "6", URL: "https://github.com/o/r/issues/6"}); err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	res, err := Pull(context.Background(), PullOptions{OpenSpecDir: dir, Provider: NewGitHubProviderFunc(ghRunner(issue, &calls)), IssueID: "5", DryRun: true})
	if err != nil || res.Slug != "versikt" {
		t.Fatalf("slug = %q (%v), want the old folder linked to this issue", res.Slug, err)
	}
}

func TestSpinoffFindsAChildMadeWithTheUnfoldedSlug(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "changes", "parent")
	mustWrite(t, filepath.Join(parent, "proposal.md"), "# Parent\n")
	mustWrite(t, filepath.Join(parent, "tasks.md"), "- [ ] 1.1 a\n")
	mustWrite(t, filepath.Join(dir, "changes", "versikt", "proposal.md"), "# Översikt\n")
	if _, err := Spinoff(context.Background(), SpinoffOptions{OpenSpecDir: dir, Parent: "parent", Text: "Översikt", DryRun: true}); err == nil || !strings.Contains(err.Error(), "versikt") {
		t.Fatalf("want the existing child named, got %v", err)
	}
}

func TestPullKeepsAChangeMadeWithTheUnfoldedSlug(t *testing.T) {
	dir := t.TempDir()
	issue := fakeIssue{Number: 5, URL: "https://github.com/o/r/issues/5", Title: "Översikt", State: "open", Body: "## Why\nx\n"}
	old := filepath.Join(dir, "changes", "versikt")
	if err := saveRef(old, "github", Ref{Provider: "github", ID: "5", URL: issue.URL}); err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	prov := NewGitHubProviderFunc(ghRunner(issue, &calls))
	res, err := Pull(context.Background(), PullOptions{OpenSpecDir: dir, Provider: prov, IssueID: "5", DryRun: true})
	if err != nil || res.Slug != "versikt" {
		t.Fatalf("pull slug = %q (%v), want the existing change versikt", res.Slug, err)
	}
	item, _ := ReadIssue(context.Background(), prov, "5")
	if slug, _ := IssueSlug(item, dir); slug != "versikt" {
		t.Fatalf("IssueSlug = %q, want versikt", slug)
	}
	if slug, _ := IssueSlug(item, ""); slug != "oversikt" {
		t.Fatalf("IssueSlug without a spec dir = %q, want oversikt", slug)
	}
	other := t.TempDir() // an unlinked old folder is not this issue's change
	if err := os.MkdirAll(filepath.Join(other, "changes", "versikt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if res, _ := Pull(context.Background(), PullOptions{OpenSpecDir: other, Provider: prov, IssueID: "5", DryRun: true}); res.Slug != "oversikt" {
		t.Fatalf("slug = %q, want oversikt", res.Slug)
	}
}

func TestPullRefusesAClosedIssueUnlessForced(t *testing.T) {
	dir := t.TempDir()
	issue := fakeIssue{Number: 6, URL: "https://github.com/o/r/issues/6", Title: "Old work", State: "CLOSED", Body: "x\n"}
	var calls [][]string
	prov := NewGitHubProviderFunc(ghRunner(issue, &calls))
	if _, err := Pull(context.Background(), PullOptions{OpenSpecDir: dir, Provider: prov, IssueID: "6"}); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("want a refusal naming the closed state, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "changes")); err == nil {
		t.Fatal("a refused pull must create nothing")
	}
	if _, err := Pull(context.Background(), PullOptions{OpenSpecDir: dir, Provider: prov, IssueID: "6", Force: true}); err != nil {
		t.Fatalf("-force pulls it: %v", err)
	}
}

func TestIssueBranchType(t *testing.T) {
	for _, tc := range []struct {
		item FetchedItem
		want string
	}{
		{FetchedItem{Title: "Add export"}, "feat"},
		{FetchedItem{Title: "Fix login"}, "fix"},
		{FetchedItem{Title: "fix: crash"}, "fix"},
		{FetchedItem{Title: "Fixtures for tests"}, "feat"},
		{FetchedItem{Title: "Fixed-width columns in the table"}, "feat"},
		{FetchedItem{Title: "Crash", Type: "Bug"}, "fix"},
		{FetchedItem{Title: "Add export", Type: "Feature"}, "feat"},
		{FetchedItem{Title: "Crash", Labels: []string{"Bug"}}, "fix"},
		{FetchedItem{Title: "Crash", Labels: []string{"type:bug"}}, "fix"},
		{FetchedItem{Title: "Crash", Labels: []string{"kind/bug"}}, "fix"},
		{FetchedItem{Title: "Crash", Labels: []string{"debugging"}}, "feat"},
	} {
		if got := IssueBranchType(tc.item); got != tc.want {
			t.Errorf("IssueBranchType(%+v) = %q, want %q", tc.item, got, tc.want)
		}
	}
}
