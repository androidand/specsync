package specsync

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// ambiguousGH answers the marker search with two issues carrying the "dup"
// marker in the given states, and records whether anything was written.
func ambiguousGH(t *testing.T, state1, state2 string, wrote *[]string) *GitHubProvider {
	t.Helper()
	return NewGitHubProviderFuncWithRepo("o/r", func(_ context.Context, args ...string) (string, error) {
		switch {
		case args[0] == "issue" && args[1] == "list":
			if !strings.Contains(strings.Join(args, " "), "state") {
				t.Errorf("marker search does not ask for the issue state: %v", args)
			}
			return `[
				{"number":1,"url":"https://github.com/o/r/issues/1","state":"` + state1 + `","body":"<!-- specsync:change=dup -->"},
				{"number":2,"url":"https://github.com/o/r/issues/2","state":"` + state2 + `","body":"<!-- specsync:change=dup -->"}
			]`, nil
		case args[0] == "issue" && (args[1] == "create" || args[1] == "edit" || args[1] == "close" || args[1] == "reopen" || args[1] == "comment"),
			args[0] == "label", args[0] == "api":
			*wrote = append(*wrote, strings.Join(args[:2], " "))
			return "", nil
		default:
			return "", nil
		}
	})
}

func syncDup(t *testing.T, archived, dryRun bool, state1, state2 string) (ProviderResult, []string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "changes", "dup")
	if archived {
		dir = filepath.Join(root, "changes", "archive", "2026-01-02-dup")
	}
	mustWrite(t, filepath.Join(dir, "proposal.md"), "# Dup\n")
	mustWrite(t, filepath.Join(dir, "tasks.md"), "- [x] 1.1 done\n")

	var wrote []string
	res, err := Sync(context.Background(), Options{OpenSpecDir: root, DryRun: dryRun, Provider: ambiguousGH(t, state1, state2, &wrote)})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(res.Items) != 1 || len(res.Items[0].Providers) != 1 {
		t.Fatalf("want one item with one provider result, got %#v", res.Items)
	}
	if res.Created != 0 || res.Updated != 0 {
		t.Errorf("counts = %d created, %d updated; want 0/0 on an ambiguous match", res.Created, res.Updated)
	}
	return res.Items[0].Providers[0], wrote
}

// TestSyncSkipsArchivedChangeWithAllClosedDuplicates: an archived change whose
// marker is on several issues, all closed, is skipped with a note naming them;
// nothing is written and it is not a failure.
func TestSyncSkipsArchivedChangeWithAllClosedDuplicates(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		pr, wrote := syncDup(t, true, dryRun, "CLOSED", "CLOSED")
		if pr.Error != nil {
			t.Fatalf("dryRun=%v: error = %v, want a skip", dryRun, pr.Error)
		}
		for _, want := range []string{"archived", "closed", "issues/1", "issues/2"} {
			if !strings.Contains(pr.Skipped, want) {
				t.Errorf("dryRun=%v: skip note %q lacks %q", dryRun, pr.Skipped, want)
			}
		}
		if pr.URL != "" {
			t.Errorf("dryRun=%v: URL = %q, want none", dryRun, pr.URL)
		}
		if len(wrote) > 0 {
			t.Errorf("dryRun=%v: wrote %v, want nothing", dryRun, wrote)
		}
	}
}

// TestSyncArchivedChangeWithAnOpenDuplicateStillFails: one open candidate
// keeps the ambiguity a failure, archived or not.
func TestSyncArchivedChangeWithAnOpenDuplicateStillFails(t *testing.T) {
	pr, wrote := syncDup(t, true, false, "CLOSED", "OPEN")
	var ambig *AmbiguousMarkerError
	if !errors.As(pr.Error, &ambig) {
		t.Fatalf("error = %v, want *AmbiguousMarkerError", pr.Error)
	}
	if pr.Skipped != "" {
		t.Errorf("Skipped = %q, want none", pr.Skipped)
	}
	if len(wrote) > 0 {
		t.Errorf("wrote %v, want nothing", wrote)
	}
}

// TestSyncActiveChangeWithAllClosedDuplicatesStillFails: the skip is only for
// archived changes; an active change must be bound by hand.
func TestSyncActiveChangeWithAllClosedDuplicatesStillFails(t *testing.T) {
	pr, wrote := syncDup(t, false, false, "CLOSED", "CLOSED")
	var ambig *AmbiguousMarkerError
	if !errors.As(pr.Error, &ambig) {
		t.Fatalf("error = %v, want *AmbiguousMarkerError", pr.Error)
	}
	if pr.Skipped != "" {
		t.Errorf("Skipped = %q, want none", pr.Skipped)
	}
	if len(wrote) > 0 {
		t.Errorf("wrote %v, want nothing", wrote)
	}
}

// TestAmbiguousMarkerAllClosedUnknownStateIsOpen: a candidate whose state the
// lookup did not read counts as open, so it never relaxes the guard.
func TestAmbiguousMarkerAllClosedUnknownStateIsOpen(t *testing.T) {
	e := &AmbiguousMarkerError{Slug: "dup", Candidates: []Ref{{ID: "1", RemoteClosed: true}, {ID: "2"}}}
	if e.AllClosed() {
		t.Error("AllClosed = true with a candidate of unknown state")
	}
	if (&AmbiguousMarkerError{Slug: "dup"}).AllClosed() {
		t.Error("AllClosed = true with no candidates")
	}
}

// A marker search that fills its page may hide an open duplicate: no state
// counts as read, so the archived change still fails instead of being skipped.
func TestMarkerSearchFullPageNeverReadsAsAllClosed(t *testing.T) {
	var items []string
	for i := 1; i <= 30; i++ {
		items = append(items, fmt.Sprintf(`{"number":%d,"url":"u%d","state":"CLOSED","body":"<!-- specsync:change=dup -->"}`, i, i))
	}
	p := NewGitHubProviderFuncWithRepo("o/r", func(_ context.Context, args ...string) (string, error) {
		if args[0] == "issue" && args[1] == "list" {
			return "[" + strings.Join(items, ",") + "]", nil
		}
		return "", nil
	})
	_, err := p.Find(context.Background(), "dup")
	var ambig *AmbiguousMarkerError
	if !errors.As(err, &ambig) {
		t.Fatalf("want AmbiguousMarkerError, got %v", err)
	}
	if ambig.AllClosed() {
		t.Error("a full page of closed matches must not count as all closed")
	}
}

func TestMarkerSearchQuotesEverySlugAsOnePhrase(t *testing.T) {
	var searches []string
	p := NewGitHubProviderFuncWithRepo("o/r", func(_ context.Context, args ...string) (string, error) {
		for i, a := range args {
			if a == "--search" && i+1 < len(args) {
				searches = append(searches, args[i+1])
			}
		}
		return "[]", nil
	})
	for _, slug := range []string{"sync-design-notes", "epic:big", "big:slice-1"} {
		searches = nil
		if _, err := p.Find(context.Background(), slug); err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		want := `"specsync:change=` + slug + `" in:body`
		if len(searches) == 0 || searches[0] != want {
			t.Errorf("%s: searched %q, want %q first", slug, searches, want)
		}
	}
}
