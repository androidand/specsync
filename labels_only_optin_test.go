package specsync

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// prioritized writes the change's priority the way set-priority does.
func prioritized(t *testing.T, root, slug string, priority int) {
	t.Helper()
	if err := SaveChangeMetadata(filepath.Join(root, "changes", slug), ChangeMetadata{Priority: &priority}); err != nil {
		t.Fatalf("SaveChangeMetadata: %v", err)
	}
}

// Without -labels, a change sync leaves specsync, stage:* and a hand-set
// priority:* on an existing issue when the change sets no priority.
func TestPlainSyncLeavesAnExistingIssuesLabelsAlone(t *testing.T) {
	gh := newFakeGH()
	seeded := gh.seed(marker("do-thing")+"\n\nold body", "specsync", "stage:active", "priority:1")
	root := changeDir(t, "do-thing", "## 1. Work\n- [ ] 1.1 a\n")

	if got := syncChange(t, gh, root, "do-thing", false); got.ID != seeded.ID {
		t.Fatalf("sync did not converge on the seeded issue: %v vs %v", got, seeded)
	}
	if len(gh.added) != 0 || len(gh.removed) != 0 || len(gh.created) != 0 {
		t.Fatalf("labels changed without -labels: added=%v removed=%v created=%v", gh.added, gh.removed, gh.created)
	}
	if got := strings.Join(gh.labelsOf(seeded), ","); got != "priority:1,specsync,stage:active" {
		t.Fatalf("issue labels = %v, want all three kept", got)
	}
}

// The change's priority replaces a hand-set one, with or without -labels.
func TestChangePriorityReplacesAnotherPriorityLabel(t *testing.T) {
	for _, labels := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "labels"}[labels], func(t *testing.T) {
			gh := newFakeGH()
			seeded := gh.seed(marker("do-thing")+"\n\nold body", "priority:1", "team:x")
			root := changeDir(t, "do-thing", "## 1. Work\n- [ ] 1.1 a\n")
			prioritized(t, root, "do-thing", 2)

			syncChange(t, gh, root, "do-thing", labels)
			got := gh.labelsOf(seeded)
			if !containsStr2(got, "priority:2") || containsStr2(got, "priority:1") || !containsStr2(got, "team:x") {
				t.Fatalf("issue labels = %v, want priority:2 in place of priority:1 and team:x kept", got)
			}
			if !labels && (containsStr2(gh.added, "specsync") || containsStr2(got, "stage:active")) {
				t.Fatalf("plain sync added a managed label: added=%v", gh.added)
			}
		})
	}
}

// With -labels the reconcile runs as before: the current stage is added and a
// stale one removed. A priority the change does not set is left alone.
func TestSyncWithLabelsReconcilesStage(t *testing.T) {
	gh := newFakeGH()
	seeded := gh.seed(marker("do-thing")+"\n\nold body", "stage:triaged", "priority:1")
	root := changeDir(t, "do-thing", "## 1. Work\n- [ ] 1.1 a\n")

	syncChange(t, gh, root, "do-thing", true)
	if got := strings.Join(gh.labelsOf(seeded), ","); got != "priority:1,specsync,stage:active" {
		t.Fatalf("issue labels = %v, want priority:1,specsync,stage:active", got)
	}
	if strings.Join(gh.removed, ",") != "stage:triaged" {
		t.Fatalf("removed = %v, want only stage:triaged", gh.removed)
	}
}

func TestArchiveAddsSpecArchivedOnlyWithLabels(t *testing.T) {
	for _, labels := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "labels"}[labels], func(t *testing.T) {
			gh := newFakeGH()
			seeded := gh.seed(marker("do-thing")+"\n\nold body", "specsync", "stage:active")
			root := changeDir(t, "do-thing", "## 1. Work\n- [x] 1.1 a\n")

			_, err := Archive(context.Background(), ArchiveOptions{
				OpenSpecDir: root,
				Slug:        "do-thing",
				Provider:    gh.provider(),
				Retain:      RetentionPolicyMove,
				Labels:      labels,
			})
			if err != nil {
				t.Fatalf("Archive: %v", err)
			}
			if !labels {
				if len(gh.added) != 0 || len(gh.removed) != 0 || len(gh.created) != 0 {
					t.Fatalf("archive changed labels without -labels: added=%v removed=%v created=%v", gh.added, gh.removed, gh.created)
				}
				return
			}
			if !containsStr2(gh.labelsOf(seeded), "spec:archived") {
				t.Fatalf("issue labels = %v, want spec:archived", gh.labelsOf(seeded))
			}
		})
	}
}

// TestPullEndsIntakeWithoutAddingAStage: pull removes stage:intake and adds no stage:active, which a sync
// without -labels would never remove again.
func TestPullEndsIntakeWithoutAddingAStage(t *testing.T) {
	root := t.TempDir()
	var edits [][]string
	prov := NewGitHubProviderFuncWithRepo("o/r", func(_ context.Context, args ...string) (string, error) {
		if args[0] == "issue" && args[1] == "view" {
			return `{"number":12,"url":"https://github.com/o/r/issues/12","title":"Idea","body":"# Idea\n\nbody\n","state":"OPEN","labels":[{"name":"stage:intake"}]}`, nil
		}
		if args[0] == "issue" && args[1] == "edit" {
			edits = append(edits, args)
		}
		return "", nil
	})
	if _, err := Pull(context.Background(), PullOptions{OpenSpecDir: root, Provider: prov, IssueID: "12", Slug: "idea"}); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	joined := fmt.Sprint(edits)
	if !strings.Contains(joined, "--remove-label stage:intake") {
		t.Fatalf("pull must remove stage:intake, edits: %v", edits)
	}
	if strings.Contains(joined, "--add-label") {
		t.Fatalf("pull must add no label, edits: %v", edits)
	}
}
