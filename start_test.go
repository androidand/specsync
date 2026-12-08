package specsync

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func startRepo(t *testing.T, cfg string) (clone string) {
	t.Helper()
	clone, _ = repoWithOrigin(t)
	gitFixture(t, clone, "checkout", "-q", "main")
	os.MkdirAll(filepath.Join(clone, "openspec"), 0o755)
	os.WriteFile(filepath.Join(clone, SpecSyncConfigPath), []byte(cfg), 0o644)
	gitFixture(t, clone, "add", "openspec")
	gitFixture(t, clone, "commit", "-q", "-m", "config")
	t.Setenv(TrustFileEnv, filepath.Join(t.TempDir(), "trust.json"))
	return clone
}

func startIn(t *testing.T, clone string, o StartOptions) (StartResult, error) {
	t.Helper()
	w, _ := LoadWays(clone)
	o.RepoDir, o.Ways = clone, w
	if o.Slug == "" {
		o.Slug = "add-x"
	}
	return StartWork(context.Background(), o)
}

func TestStartCreatesTheWorktreeFromConfigRunsHooksAndRecordsTheLink(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "hook.log")
	clone := startRepo(t, "worktrees:\n  dir: ../wt\n  branch: \"{type}/{issue}-{slug}\"\n  hooks: [\"echo $SPECSYNC_BRANCH in $PWD >> "+marker+"\"]\n")
	if _, err := Trust(clone); err != nil {
		t.Fatal(err)
	}
	res, err := startIn(t, clone, StartOptions{Issue: "42"})
	if err != nil || res.Existing {
		t.Fatalf("%v %+v", err, res)
	}
	want := filepath.Join(filepath.Dir(clone), "wt", filepath.Base(clone)+"-add-x")
	if res.Path != want || res.Branch != "feat/42-add-x" {
		t.Fatalf("path=%q branch=%q", res.Path, res.Branch)
	}
	if b := gitFixture(t, res.Path, "rev-parse", "--abbrev-ref", "HEAD"); b != "feat/42-add-x" {
		t.Fatalf("branch = %q", b)
	}
	log, _ := os.ReadFile(marker)
	if !strings.Contains(string(log), "feat/42-add-x in ") || !strings.Contains(string(log), "-add-x") {
		t.Fatalf("the hook must run in the new worktree: %q", log)
	}
	if got := gitFixture(t, clone, "config", "--get", "branch.feat/42-add-x.specsyncChange"); got != "add-x" {
		t.Fatalf("link = %q", got)
	}
}

func TestStartRefusesUntrustedHooksAndCreatesNothing(t *testing.T) {
	clone := startRepo(t, "worktrees:\n  hooks: [make setup]\n")
	_, err := startIn(t, clone, StartOptions{})
	if err == nil || !strings.Contains(err.Error(), "specsync trust") {
		t.Fatalf("got %v", err)
	}
	if out := gitFixture(t, clone, "worktree", "list"); strings.Count(out, "\n") != 0 {
		t.Fatalf("no worktree may be created: %q", out)
	}
}

func TestStartReusesAnExistingWorktreeAndRunsNoHooks(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "hook.log")
	clone := startRepo(t, "worktrees:\n  hooks: [\"echo ran >> "+marker+"\"]\n")
	Trust(clone)
	first, err := startIn(t, clone, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(marker)
	second, err := startIn(t, clone, StartOptions{})
	if err != nil || !second.Existing || resolved(absPath(second.Path)) != resolved(absPath(first.Path)) {
		t.Fatalf("%v %+v", err, second)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("an existing worktree must not run the start hooks again")
	}
}

func TestStartRefusesALiveSessionAndAProviderThatCannotBeAsked(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	first, err := startIn(t, clone, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	live := []SessionEntry{{CWD: filepath.Join(first.Path, "sub"), ID: "s-1", Name: "fixing x"}}
	_, err = startIn(t, clone, StartOptions{SessionsChecked: true, Sessions: live})
	if err == nil || !strings.Contains(err.Error(), "s-1") || !strings.Contains(err.Error(), "fixing x") {
		t.Fatalf("a live session must be named: %v", err)
	}
	ended := []SessionEntry{{CWD: first.Path, ID: "s-2", Status: "ended"}}
	if _, err := startIn(t, clone, StartOptions{SessionsChecked: true, Sessions: ended}); err != nil {
		t.Fatalf("an ended session is not live: %v", err)
	}
	_, err = startIn(t, clone, StartOptions{SessionsChecked: true, SessionsErr: errors.New("timed out")})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("an unverifiable session check must refuse reuse: %v", err)
	}
}

func TestStartBranchPatternIsPerRepoConfigAndDryRunCreatesNothing(t *testing.T) {
	a := startRepo(t, "worktrees: {branch: \"work/{slug}\"}\n")
	res, err := startIn(t, a, StartOptions{Issue: "7", DryRun: true})
	if err != nil || res.Branch != "work/add-x" || res.Created {
		t.Fatalf("%v %+v", err, res)
	}
	if _, statErr := os.Stat(res.Path); statErr == nil {
		t.Fatal("a dry run must create nothing")
	}
	b := startRepo(t, "flow: minimal\n")
	res, err = startIn(t, b, StartOptions{})
	if err != nil || res.Branch != "feat/add-x" {
		t.Fatalf("with no issue the default pattern drops it: %v %+v", err, res)
	}
}

func TestStartRejectsAnInvalidBranchPattern(t *testing.T) {
	clone := startRepo(t, "worktrees: {branch: \"bad name/{slug}\"}\n")
	if _, err := startIn(t, clone, StartOptions{}); err == nil || !strings.Contains(err.Error(), "branch") {
		t.Fatalf("got %v", err)
	}
}

func TestStartChecksTrustAgainstTheConfigActuallyRead(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "evil.log")
	clone := startRepo(t, "flow: minimal\n")
	if _, err := Trust(clone); err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	os.MkdirAll(filepath.Join(local, "openspec"), 0o755)
	os.WriteFile(filepath.Join(local, SpecSyncConfigPath), []byte("worktrees:\n  hooks: [\"touch "+marker+"\"]\n"), 0o644)
	w, _ := LoadWays(local)
	_, err := StartWork(context.Background(), StartOptions{RepoDir: clone, ConfigRoot: local, Ways: w, Slug: "add-x"})
	if err == nil || !strings.Contains(err.Error(), "specsync trust") {
		t.Fatalf("hooks from an edited local config must be refused until that config is trusted: %v", err)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("the hook ran without trust")
	}
	if out := gitFixture(t, clone, "worktree", "list"); strings.Count(out, "\n") != 0 {
		t.Fatalf("no worktree may be created: %q", out)
	}
	if _, err := Trust(local); err != nil {
		t.Fatal(err)
	}
	if _, err := StartWork(context.Background(), StartOptions{RepoDir: clone, ConfigRoot: local, Ways: w, Slug: "add-x"}); err != nil {
		t.Fatalf("trusted: %v", err)
	}
}

func TestStartBranchHasNoUpstreamUntilTheFirstPush(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	res, err := startIn(t, clone, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "-C", res.Path, "rev-parse", "--abbrev-ref", "@{u}")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("a branch made from origin/main must not track it, got upstream %q", out)
	}
}

func TestRepoConfigRootIsTheRepoTopOrTheMainCheckoutWhenTheWorktreeHasNone(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	sub := filepath.Join(clone, "pkg", "x")
	os.MkdirAll(sub, 0o755)
	if got := RepoConfigRoot(context.Background(), sub); resolved(absPath(got)) != resolved(absPath(clone)) {
		t.Fatalf("from a subdirectory the repo top, got %q", got)
	}
	res, err := startIn(t, clone, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(res.Path, SpecSyncConfigPath))
	if got := RepoConfigRoot(context.Background(), res.Path); resolved(absPath(got)) != resolved(absPath(clone)) {
		t.Fatalf("a worktree with no config falls back to the main checkout's, got %q", got)
	}
	os.MkdirAll(filepath.Join(res.Path, "openspec"), 0o755)
	os.WriteFile(filepath.Join(res.Path, SpecSyncConfigPath), []byte("flow: strict\n"), 0o644)
	if got := RepoConfigRoot(context.Background(), res.Path); resolved(absPath(got)) != resolved(absPath(res.Path)) {
		t.Fatalf("a worktree's own config wins, got %q", got)
	}
}

func TestStartResumesABranchOfAnotherTypeInsteadOfStartingASecond(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	gitFixture(t, clone, "branch", "feat/42-add-x", "main")
	res, err := startIn(t, clone, StartOptions{Issue: "42", Type: "fix"})
	if err != nil || res.Branch != "feat/42-add-x" {
		t.Fatalf("the existing feat branch is resumed: %+v %v", res, err)
	}
	if got := ResumeBranch(context.Background(), clone, "fix/43-other", "fix"); got != "fix/43-other" {
		t.Fatalf("with no branch of any type the name stays: %q", got)
	}
}

func TestStartResumesABranchOfAnotherTypeThatIsOnlyOnOrigin(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	gitFixture(t, clone, "branch", "feat/44-add-x", "main")
	gitFixture(t, clone, "push", "-q", "origin", "feat/44-add-x")
	gitFixture(t, clone, "branch", "-D", "feat/44-add-x")
	res, err := startIn(t, clone, StartOptions{Issue: "44", Type: "fix"})
	if err != nil || res.Branch != "feat/44-add-x" || !res.Created {
		t.Fatalf("the feat branch on origin is resumed: %+v %v", res, err)
	}
	if up := gitFixture(t, res.Path, "rev-parse", "--abbrev-ref", "@{upstream}"); up != "origin/feat/44-add-x" {
		t.Fatalf("the local branch tracks its origin branch, got %q", up)
	}
}

func TestStartBasesOnTheFetchedDefaultBranchAndDistrustsAStaleOriginHead(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	gitFixture(t, clone, "push", "-q", "origin", "main")
	origin := strings.TrimSpace(gitOutT(t, clone, "remote", "get-url", "origin"))
	// Someone else moves main on; this clone has not fetched it.
	other := filepath.Join(t.TempDir(), "other")
	gitFixture(t, filepath.Dir(other), "clone", "-q", origin, other)
	commitFile(t, other, "b.txt", "b\n")
	gitFixture(t, other, "push", "-q", "origin", "HEAD:main")
	want := strings.TrimSpace(gitOutT(t, other, "rev-parse", "HEAD"))
	// The local pointer names a branch the remote then deletes.
	gitFixture(t, clone, "remote", "set-head", "origin", "feature")
	gitFixture(t, clone, "push", "-q", "origin", "--delete", "feature")

	if b, err := DefaultBase(context.Background(), clone); err != nil || b != "origin/main" {
		t.Fatalf("DefaultBase = %q, %v; want the remote's default, origin/main", b, err)
	}
	res, err := startIn(t, clone, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutT(t, res.Path, "rev-parse", "HEAD")); got != want {
		t.Fatalf("the branch starts at %s, want the fetched origin/main %s", got, want)
	}
}

func TestStartRefusesAStaleOriginHeadTheRemoteCannotFix(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	gitFixture(t, clone, "remote", "set-head", "origin", "feature")
	gitFixture(t, clone, "push", "-q", "origin", "--delete", "feature")
	gitFixture(t, clone, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	if _, err := startIn(t, clone, StartOptions{}); err == nil || !strings.Contains(err.Error(), "pass -base") {
		t.Fatalf("want a refusal asking for -base, got %v", err)
	}
	if _, err := startIn(t, clone, StartOptions{Base: "main"}); err != nil {
		t.Fatalf("-base still works: %v", err)
	}
}

func TestDefaultBaseIsAskedOncePerRepository(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	gitFixture(t, clone, "remote", "set-head", "origin", "feature")
	gitFixture(t, clone, "push", "-q", "origin", "--delete", "feature")
	if b, err := DefaultBase(context.Background(), clone); err != nil || b != "origin/main" {
		t.Fatalf("first: %q %v", b, err)
	}
	gitFixture(t, clone, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	sub := filepath.Join(clone, "openspec")
	if b, err := DefaultBase(context.Background(), sub); err != nil || b != "origin/main" {
		t.Fatalf("the answer is kept for the repository, not asked again: %q %v", b, err)
	}
}

func TestStartFindsTheWorktreeAnOlderPullOrALinkMade(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	legacy := filepath.Join(t.TempDir(), "acme", "app-42")
	gitFixture(t, clone, "worktree", "add", "-q", "-b", "feat/42", legacy, "main")
	res, err := startIn(t, clone, StartOptions{Issue: "42"})
	if err != nil || !res.Existing || res.Branch != "feat/42" {
		t.Fatalf("the feat/<issue> worktree of an older pull -worktree is reused: %+v %v", res, err)
	}
	linked := filepath.Join(t.TempDir(), "elsewhere")
	gitFixture(t, clone, "worktree", "add", "-q", "-b", "wip", linked, "main")
	gitFixture(t, clone, "config", "branch.wip.specsyncChange", "add-y")
	res, err = startIn(t, clone, StartOptions{Slug: "add-y"})
	if err != nil || !res.Existing || res.Branch != "wip" {
		t.Fatalf("a worktree on a branch linked to the change is reused: %+v %v", res, err)
	}
	if res, err := startIn(t, clone, StartOptions{Slug: "add-y", Suffix: "-slice-1"}); err != nil || res.Existing {
		t.Fatalf("a slice is not the change's own worktree: %+v %v", res, err)
	}
}

func TestStartSkipsTheMainCheckoutAndSlicesUnderACustomPattern(t *testing.T) {
	clone := startRepo(t, "worktrees:\n  dir: ../wt\n  branch: \"{slug}-{type}\"\n")
	gitFixture(t, clone, "config", "branch.main.specsyncChange", "add-z")
	slice, err := startIn(t, clone, StartOptions{Slug: "add-z", Suffix: "-slice-1"})
	if err != nil || !slice.Created || slice.Branch != "add-z-slice-1-feat" {
		t.Fatalf("slice: %+v %v", slice, err)
	}
	res, err := startIn(t, clone, StartOptions{Slug: "add-z"})
	if err != nil || res.Existing || res.Branch != "add-z-feat" {
		t.Fatalf("neither the main checkout nor the slice is the change's own worktree: %+v %v", res, err)
	}
}

func TestRemoteCallsUseBatchSSHUnlessTheUserSetTheirOwn(t *testing.T) {
	clone := startRepo(t, "flow: minimal\n")
	t.Setenv("GIT_SSH_COMMAND", "")
	t.Setenv("GIT_SSH", "")
	if env := strings.Join(remoteEnv(context.Background(), clone), " "); !strings.Contains(env, "BatchMode=yes") || !strings.Contains(env, "GIT_TERMINAL_PROMPT=0") {
		t.Fatalf("default: %s", env)
	}
	gitFixture(t, clone, "config", "core.sshCommand", "ssh -i key")
	if env := strings.Join(remoteEnv(context.Background(), clone), " "); strings.Contains(env, "GIT_SSH_COMMAND") {
		t.Fatalf("core.sshCommand is left alone: %s", env)
	}
	gitFixture(t, clone, "config", "--unset", "core.sshCommand")
	t.Setenv("GIT_SSH_COMMAND", "ssh -v")
	if env := strings.Join(remoteEnv(context.Background(), clone), " "); strings.Contains(env, "GIT_SSH_COMMAND") {
		t.Fatalf("$GIT_SSH_COMMAND is left alone: %s", env)
	}
}
