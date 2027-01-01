package specsync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeOrcaRemove stands in for `orca worktree show|rm`. show answers with the
// given reply; rm removes the worktree like Orca does, or fails with rmErr.
func fakeOrcaRemove(t *testing.T, show string, rmErr error, alsoDeleteBranch bool) *[][]string {
	t.Helper()
	var calls [][]string
	prev := runOrcaFn
	runOrcaFn = func(ctx context.Context, dir string, argv []string) (string, error) {
		calls = append(calls, argv)
		if argv[2] == "show" {
			return strings.ReplaceAll(show, "PATH", strings.TrimPrefix(argv[4], "path:")), nil
		}
		if rmErr != nil {
			return "terminals did not exit", rmErr
		}
		// Real Orca (1.4.x) resolves a symlinked path: in show but not in rm.
		_, path, ok := strings.Cut(argv[4], "::")
		if !ok {
			return `{"ok":false,"error":{"code":"selector_not_found"}}`, errors.New("exit status 1")
		}
		if _, err := gitIn(ctx, dir, "worktree", "remove", path); err != nil {
			return "", err
		}
		if alsoDeleteBranch {
			return gitIn(ctx, dir, "branch", "-D", "feat/42-thing")
		}
		return "{}", nil
	}
	t.Cleanup(func() { runOrcaFn = prev })
	return &calls
}

const (
	orcaManaged   = `{"ok":true,"result":{"worktree":{"id":"repo::PATH"}}}`
	orcaUnmanaged = `{"ok":false,"error":{"code":"selector_not_found"}}`
	orcaDown      = `{"ok":false,"error":{"code":"runtime_unavailable"}}`
)

func applyWithOrca(t *testing.T, f *cleanupFixture) CleanupItem {
	t.Helper()
	items := mergedCandidate(t, f)
	return only(t, ApplyCleanup(context.Background(), items, CleanupOptions{Orca: "/bin/orca"}))
}

func assertRemoved(t *testing.T, f *cleanupFixture, it CleanupItem) {
	t.Helper()
	if it.Error != "" {
		t.Fatal(it.Error)
	}
	if _, err := os.Stat(f.wt); err == nil {
		t.Fatal("the worktree must be gone")
	}
	if f.branchExists(f.main, "feat/42-thing") {
		t.Fatal("the local branch must be deleted")
	}
}

func TestCleanupRemovesAnOrcaWorkspaceThroughOrca(t *testing.T) {
	f := newCleanupFixture(t)
	calls := fakeOrcaRemove(t, orcaManaged, nil, false)
	it := applyWithOrca(t, f)
	assertRemoved(t, f, it)
	want := []string{"/bin/orca", "worktree", "rm", "--worktree", "id:repo::" + it.Worktree, "--json"}
	if got := (*calls)[len(*calls)-1]; !slices.Equal(got, want) {
		t.Fatalf("argv = %q, want %q (no --force, --delete-branch or --run-hooks)", got, want)
	}
}

// Older Orca hosts delete a merged branch themselves.
func TestCleanupAcceptsABranchOrcaAlreadyDeleted(t *testing.T) {
	f := newCleanupFixture(t)
	fakeOrcaRemove(t, orcaManaged, nil, true)
	assertRemoved(t, f, applyWithOrca(t, f))
}

func TestCleanupKeepsWhatOrcaRefusesToRemove(t *testing.T) {
	f := newCleanupFixture(t)
	fakeOrcaRemove(t, orcaManaged, errors.New("exit status 1"), false)
	it := applyWithOrca(t, f)
	if !strings.Contains(it.Error, "terminals did not exit") {
		t.Fatalf("error = %q", it.Error)
	}
	if _, err := os.Stat(f.wt); err != nil || !f.branchExists(f.main, "feat/42-thing") {
		t.Fatal("the worktree and branch must stay")
	}
}

func TestCleanupUsesGitWhenOrcaDoesNotManageOrAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		show string
		note bool
	}{
		"unmanaged": {orcaUnmanaged, false},
		"closed":    {orcaDown, true},
		"garbage":   {"Orca is not running", true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newCleanupFixture(t)
			calls := fakeOrcaRemove(t, tc.show, errors.New("rm must not be called"), false)
			it := applyWithOrca(t, f)
			assertRemoved(t, f, it)
			for _, c := range *calls {
				if c[2] == "rm" {
					t.Fatalf("called %q", c)
				}
			}
			if got := strings.Contains(strings.Join(it.Done, "\n"), "Orca did not answer"); got != tc.note {
				t.Fatalf("note = %v, want %v: %v", got, tc.note, it.Done)
			}
		})
	}
}

func TestCleanupDryRunNamesTheOrcaRemoval(t *testing.T) {
	f := newCleanupFixture(t)
	calls := fakeOrcaRemove(t, orcaManaged, nil, false)
	f.squashIntoMain()
	row := f.row(&ChangeRequest{Number: 7, State: "merged", Base: "main", HeadSHA: f.head()})
	items := PlanCleanup(context.Background(), []ChangeTopology{row}, CleanupOptions{Orca: "/bin/orca"})
	if steps := strings.Join(only(t, items).Steps, "\n"); !strings.Contains(steps, "through Orca") {
		t.Fatalf("steps = %s", steps)
	}
	if _, err := os.Stat(filepath.Join(f.wt)); err != nil || len(*calls) != 1 || (*calls)[0][2] != "show" {
		t.Fatalf("a dry run only reads: %q", *calls)
	}
}

// Accepting unverified sessions never overrides Orca's own refusal.
func TestCleanupKeepsARefusedWorkspaceWithAssumeNoSessions(t *testing.T) {
	f := newCleanupFixture(t)
	fakeOrcaRemove(t, orcaManaged, errors.New("exit status 1"), false)
	items := mergedCandidate(t, f)
	it := only(t, ApplyCleanup(context.Background(), items, CleanupOptions{Orca: "/bin/orca", SessionsUnverified: true, AssumeNoSessions: true}))
	if !strings.Contains(it.Error, "terminals did not exit") {
		t.Fatalf("error = %q", it.Error)
	}
	if _, err := os.Stat(f.wt); err != nil || !f.branchExists(f.main, "feat/42-thing") {
		t.Fatal("the worktree and branch must stay")
	}
}

// A slow Orca may well manage the worktree, so git must not remove it.
func TestCleanupKeepsTheWorktreeWhenOrcaTimesOut(t *testing.T) {
	f := newCleanupFixture(t)
	prevRun, prevTimeout := runOrcaFn, orcaShowTimeout
	orcaShowTimeout = 10 * time.Millisecond
	runOrcaFn = func(ctx context.Context, _ string, _ []string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	t.Cleanup(func() { runOrcaFn, orcaShowTimeout = prevRun, prevTimeout })
	it := applyWithOrca(t, f)
	if !strings.Contains(it.Error, "did not answer in time") {
		t.Fatalf("error = %q, done = %v", it.Error, it.Done)
	}
	if _, err := os.Stat(f.wt); err != nil || !f.branchExists(f.main, "feat/42-thing") {
		t.Fatal("the worktree and branch must stay")
	}
}
