package specsync

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sliceRepo(t *testing.T) (repo, changeDir string) {
	t.Helper()
	root := t.TempDir()
	repo = filepath.Join(root, "app")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		runGitS(t, repo, args...)
	}
	changeDir = filepath.Join(repo, "openspec", "changes", "big-thing")
	mustWrite(t, filepath.Join(changeDir, "proposal.md"), "# Big thing\n")
	mustWrite(t, filepath.Join(changeDir, "tasks.md"),
		"# Tasks\n\n## Slice 1: Parser\ncontract: parse\n- [ ] a\n\n## Slice 2: Commands\nafter: 1\ncontract: list\n- [ ] b\n\n## Slice 3: Docs\ncontract: docs\n- [ ] c\n")
	return repo, changeDir
}

func runGitS(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestStartSlice_StackedOnThePreviousSliceAndBindingRecorded(t *testing.T) {
	repo, changeDir := sliceRepo(t)
	wt := filepath.Join(filepath.Dir(repo), "worktrees")
	opts := func(n int) StartSliceOptions {
		return StartSliceOptions{RepoDir: repo, ChangeDir: changeDir, Slug: "big-thing", IssueID: "42", N: n, Ways: Ways{Worktrees: WorktreeConfig{Dir: wt}}, Base: "main"}
	}
	r1, err := StartSlice(context.Background(), opts(1))
	if err != nil {
		t.Fatal(err)
	}
	if r1.Branch != "feat/42-big-thing-slice-1" || r1.Base != "main" || r1.Stacked || !r1.Created {
		t.Fatalf("slice 1 = %+v", r1)
	}
	runGitS(t, r1.Worktree, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "slice one work")

	r2, err := StartSlice(context.Background(), opts(2))
	if err != nil {
		t.Fatal(err)
	}
	if r2.Base != r1.Branch || !r2.Stacked || r2.Branch != "feat/42-big-thing-slice-2" {
		t.Fatalf("slice 2 must be based on slice 1's branch: %+v", r2)
	}
	if subj := runGitS(t, r2.Worktree, "log", "-1", "--format=%s"); subj != "slice one work" {
		t.Fatalf("slice 2 does not contain slice 1's commit, head is %q", subj)
	}
	bind, err := LoadSliceBindings(changeDir)
	if err != nil || bind[2].Branch != r2.Branch || bind[2].Base != r1.Branch || bind[1].Worktree != r1.Worktree {
		t.Fatalf("bindings = %+v, %v", bind, err)
	}
}

func TestStartSlice_UnstackedUsesTheBaseAndIsIdempotent(t *testing.T) {
	repo, changeDir := sliceRepo(t)
	wt := filepath.Join(filepath.Dir(repo), "worktrees")
	o := StartSliceOptions{RepoDir: repo, ChangeDir: changeDir, Slug: "big-thing", N: 3, Ways: Ways{Worktrees: WorktreeConfig{Dir: wt}}, Base: "main"}
	r, err := StartSlice(context.Background(), o)
	if err != nil || r.Stacked || r.Base != "main" || r.Branch != "feat/big-thing-slice-3" {
		t.Fatalf("unstacked: %+v %v", r, err)
	}
	again, err := StartSlice(context.Background(), o)
	if err != nil || again.Created || again.Worktree != r.Worktree {
		t.Fatalf("a second start must change nothing: %+v %v", again, err)
	}
}

func TestStartSlice_RefusesBeforeThePreviousSliceHasABranch(t *testing.T) {
	repo, changeDir := sliceRepo(t)
	_, err := StartSlice(context.Background(), StartSliceOptions{RepoDir: repo, ChangeDir: changeDir, Slug: "big-thing", N: 2, Base: "main", Ways: Ways{Worktrees: WorktreeConfig{Dir: filepath.Join(filepath.Dir(repo), "worktrees")}}})
	if err == nil || !strings.Contains(err.Error(), "slice 1") {
		t.Fatalf("want an error naming slice 1, got %v", err)
	}
}

func TestStartSlice_DryRunAndUnknownSliceChangeNothing(t *testing.T) {
	repo, changeDir := sliceRepo(t)
	wt := filepath.Join(filepath.Dir(repo), "worktrees")
	before := runGitS(t, repo, "branch", "--list")
	r, err := StartSlice(context.Background(), StartSliceOptions{RepoDir: repo, ChangeDir: changeDir, Slug: "big-thing", N: 1, Base: "main", Ways: Ways{Worktrees: WorktreeConfig{Dir: wt}}, DryRun: true})
	if err != nil || r.Branch == "" || r.Created {
		t.Fatalf("dry run: %+v %v", r, err)
	}
	if _, statErr := os.Stat(wt); statErr == nil {
		t.Fatal("dry run must not create the worktree folder")
	}
	if runGitS(t, repo, "branch", "--list") != before {
		t.Fatal("dry run must not create a branch")
	}
	if _, err := os.Stat(filepath.Join(changeDir, ".specsync", "slices.json")); err == nil {
		t.Fatal("dry run must not record a binding")
	}
	if _, err := StartSlice(context.Background(), StartSliceOptions{RepoDir: repo, ChangeDir: changeDir, Slug: "big-thing", N: 9, Base: "main"}); err == nil {
		t.Fatal("an undeclared slice cannot be started")
	}
}

func TestStartSlice_FromALinkedWorktreeUsesTheMainRepoName(t *testing.T) {
	repo, changeDir := sliceRepo(t)
	linked := filepath.Join(filepath.Dir(repo), "app-wip")
	runGitS(t, repo, "worktree", "add", "-q", "-b", "wip", linked, "main")
	linkedChange := filepath.Join(linked, "openspec", "changes", "big-thing")
	if err := os.MkdirAll(filepath.Dir(linkedChange), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(linkedChange, "tasks.md"), mustRead(t, filepath.Join(changeDir, "tasks.md")))
	r, err := StartSlice(context.Background(), StartSliceOptions{RepoDir: linked, ChangeDir: linkedChange, Slug: "big-thing", N: 1, Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(filepath.Dir(repo))
	if filepath.Base(r.Worktree) != "app-big-thing-slice-1" || filepath.Dir(r.Worktree) != filepath.Join(resolved, "worktrees") {
		t.Fatalf("worktree = %s; want it named from the main repo, next to it", r.Worktree)
	}
	got, err := LoadSliceBindings(changeDir)
	if err != nil || got[1].Branch != r.Branch {
		t.Fatalf("the main checkout must see the binding: %+v %v", got, err)
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestStartSlice_AfterAMergedAndDeletedSliceBasesOnTheBase(t *testing.T) {
	repo, changeDir := sliceRepo(t)
	wt := filepath.Join(filepath.Dir(repo), "worktrees")
	o := func(n int) StartSliceOptions {
		return StartSliceOptions{RepoDir: repo, ChangeDir: changeDir, Slug: "big-thing", N: n, Ways: Ways{Worktrees: WorktreeConfig{Dir: wt}}, Base: "main"}
	}
	r1, err := StartSlice(context.Background(), o(1))
	if err != nil {
		t.Fatal(err)
	}
	runGitS(t, repo, "worktree", "remove", "--force", r1.Worktree)
	runGitS(t, repo, "branch", "-D", r1.Branch)
	r2, err := StartSlice(context.Background(), o(2))
	if err != nil {
		t.Fatalf("a deleted (merged) previous slice must not block the next: %v", err)
	}
	if r2.Base != "main" || r2.Stacked {
		t.Fatalf("base = %q stacked = %v, want main and not stacked", r2.Base, r2.Stacked)
	}
}

func TestStartSlice_StacksOnARemoteOnlyBranch(t *testing.T) {
	repo, changeDir := sliceRepo(t)
	origin := filepath.Join(filepath.Dir(repo), "origin.git")
	runGitS(t, filepath.Dir(repo), "init", "-q", "--bare", origin)
	runGitS(t, repo, "remote", "add", "origin", origin)
	wt := filepath.Join(filepath.Dir(repo), "worktrees")
	o := func(n int) StartSliceOptions {
		return StartSliceOptions{RepoDir: repo, ChangeDir: changeDir, Slug: "big-thing", N: n, Ways: Ways{Worktrees: WorktreeConfig{Dir: wt}}, Base: "main"}
	}
	r1, err := StartSlice(context.Background(), o(1))
	if err != nil {
		t.Fatal(err)
	}
	runGitS(t, r1.Worktree, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "slice one work")
	runGitS(t, repo, "push", "-q", "origin", r1.Branch)
	runGitS(t, repo, "fetch", "-q", "origin")
	runGitS(t, repo, "worktree", "remove", "--force", r1.Worktree)
	runGitS(t, repo, "branch", "-D", r1.Branch)
	r2, err := StartSlice(context.Background(), o(2))
	if err != nil {
		t.Fatal(err)
	}
	if r2.Base != "origin/"+r1.Branch || !r2.Stacked {
		t.Fatalf("base = %q stacked = %v, want origin/%s", r2.Base, r2.Stacked, r1.Branch)
	}
	if subj := runGitS(t, r2.Worktree, "log", "-1", "--format=%s"); subj != "slice one work" {
		t.Fatalf("head = %q", subj)
	}
}

func TestStartSlice_BranchTypeIsTheOneGiven(t *testing.T) {
	repo, changeDir := sliceRepo(t)
	r, err := StartSlice(context.Background(), StartSliceOptions{RepoDir: repo, ChangeDir: changeDir, Slug: "big-thing", IssueID: "7", Type: "fix", N: 1, Base: "main", DryRun: true})
	if err != nil || r.Branch != "fix/7-big-thing-slice-1" {
		t.Fatalf("got %+v %v", r, err)
	}
}
