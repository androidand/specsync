package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	specsync "github.com/androidand/specsync"
)

func commitAll(t *testing.T, repo, msg string) {
	t.Helper()
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", msg)
}

func TestGatesDryRunListsAndRunsNothing(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	marker := filepath.Join(t.TempDir(), "ran")
	repo, env := waysRepo(t, "gates:\n  - {name: t, run: \"touch "+marker+"\"}\n")
	out, err := runIn(t, bin, repo, env, "gates", "-dry-run")
	if err != nil || !strings.Contains(out, "t: touch") || !strings.Contains(out, "not trusted") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("a dry run must run nothing")
	}
}

func TestGatesRefuseUntrustedThenRunAndStampAfterTrust(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	marker := filepath.Join(t.TempDir(), "ran")
	repo, env := waysRepo(t, "gates:\n  - {name: t, run: \"touch "+marker+"\"}\n")
	commitAll(t, repo, "config")
	out, err := runIn(t, bin, repo, env, "gates")
	if err == nil || !strings.Contains(out, "specsync trust") {
		t.Fatalf("untrusted must refuse: err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("nothing may run before trust")
	}
	if out, err := runIn(t, bin, repo, env, "trust", "-yes"); err != nil {
		t.Fatalf("trust: %v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "gates")
	if err != nil || !strings.Contains(out, "stamped") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(marker); statErr != nil {
		t.Fatal("the gate must have run")
	}
}

func TestGatesFailureExitsNonZero(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "gates:\n  - {name: bad, run: \"exit 2\"}\n")
	commitAll(t, repo, "config")
	runIn(t, bin, repo, env, "trust", "-yes")
	out, err := runIn(t, bin, repo, env, "gates")
	if err == nil || !strings.Contains(out, "gates failed") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestTrustListsWorktreeHooksWithTheGates(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "gates:\n  - {name: t, run: make test}\nworktrees:\n  hooks: [make setup]\n")
	out, err := runIn(t, bin, repo, env, "trust")
	if err != nil || !strings.Contains(out, "$ make test") || !strings.Contains(out, "$ make setup") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func withIdentity(env []string) []string {
	return append(env, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
}

func TestSaveDryRunListsFilesAndChangesNothing(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "flow: minimal\n")
	env = withIdentity(env)
	commitAll(t, repo, "config")
	os.WriteFile(filepath.Join(repo, "openspec", "specsync.yml"), []byte("flow: minimal\n# edit\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "save", "-m", "edit config", "-dry-run")
	if err != nil || !strings.Contains(out, "openspec/specsync.yml") || !strings.Contains(out, "DRY RUN") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if st := gitStatus(t, repo); !strings.Contains(st, "M openspec/specsync.yml") {
		t.Fatalf("dry run must leave the change uncommitted: %q", st)
	}
}

func TestSaveRefusesASecretAndCommitsOtherwiseWithoutPushing(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "flow: minimal\n")
	env = withIdentity(env)
	commitAll(t, repo, "config")
	os.WriteFile(filepath.Join(repo, ".env.local"), []byte("A=1\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "save", "-m", "x", "-add", ".env.local")
	if err == nil || !strings.Contains(out, ".env.local") || !strings.Contains(out, "refusing") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	os.WriteFile(filepath.Join(repo, "ok.txt"), []byte("ok\n"), 0o644)
	out, err = runIn(t, bin, repo, env, "save", "-m", "add ok", "-add", "ok.txt")
	if err != nil || !strings.Contains(out, "not pushed") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if st := gitStatus(t, repo); !strings.Contains(st, "?? .env.local") || strings.Contains(st, "ok.txt") {
		t.Fatalf("status = %q", st)
	}
}

func TestParkSetsTheStageAddsANoteAndCommitsItWhenTracked(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "flow: minimal\n")
	env = withIdentity(env)
	change := filepath.Join(repo, "openspec", "changes", "add-x")
	os.MkdirAll(change, 0o755)
	os.WriteFile(filepath.Join(change, "proposal.md"), []byte("# Add x\n"), 0o644)
	os.WriteFile(filepath.Join(change, "tasks.md"), []byte("- [ ] 1.1 a\n"), 0o644)
	gitIn(t, repo, "checkout", "-q", "-b", "feat/add-x")
	commitAll(t, repo, "spec")
	out, err := runIn(t, bin, repo, env, "park", "-m", "waiting on the API", "-stage", "blocked", "-dry-run")
	if err != nil || !strings.Contains(out, "DRY RUN") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if st := gitStatus(t, repo); st != "" {
		t.Fatalf("a dry run must not touch anything: %q", st)
	}
	out, err = runIn(t, bin, repo, env, "park", "-m", "waiting on the API", "-stage", "blocked")
	if err != nil {
		t.Fatalf("err=%v\n%s", err, out)
	}
	note, _ := os.ReadFile(filepath.Join(change, "discoveries.md"))
	if !strings.Contains(string(note), "- parked: waiting on the API") {
		t.Fatalf("note = %q", note)
	}
	if st := gitStatus(t, repo); st != "" {
		t.Fatalf("park must commit the stage and note it wrote: %q", st)
	}
}

func TestParkNeedsAMessageAndAKnownChange(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "flow: minimal\n")
	env = withIdentity(env)
	if out, err := runIn(t, bin, repo, env, "park"); err == nil || !strings.Contains(out, "-m") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if out, err := runIn(t, bin, repo, env, "park", "-m", "x"); err == nil || !strings.Contains(out, "which change") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestSaveSyncNeedsAKnownChangeAndCommitsNothingWithoutOne(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "flow: minimal\n")
	env = withIdentity(env)
	commitAll(t, repo, "config")
	os.WriteFile(filepath.Join(repo, "openspec", "specsync.yml"), []byte("flow: minimal\n# edit\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "save", "-m", "edit", "-sync")
	if err == nil || !strings.Contains(out, "which change") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if st := gitStatus(t, repo); !strings.Contains(st, "M openspec/specsync.yml") {
		t.Fatalf("nothing may be committed when -sync cannot run: %q", st)
	}
}

func updateRepo(t *testing.T) (clone string, env []string, advance func()) {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", origin)
	clone = filepath.Join(root, "clone")
	gitIn(t, root, "clone", "-q", origin, clone)
	_, env = firstUseEnv(t)
	env = withIdentity(env)
	gitIn(t, clone, "checkout", "-q", "-b", "main")
	os.WriteFile(filepath.Join(clone, "a.txt"), []byte("a\n"), 0o644)
	commitAll(t, clone, "a")
	gitIn(t, clone, "push", "-q", "-u", "origin", "main")
	gitIn(t, clone, "remote", "set-head", "origin", "main")
	gitIn(t, clone, "checkout", "-q", "-b", "feature")
	os.WriteFile(filepath.Join(clone, "mine.txt"), []byte("mine\n"), 0o644)
	commitAll(t, clone, "mine")
	advance = func() {
		other := filepath.Join(root, "other")
		gitIn(t, root, "clone", "-q", origin, other)
		os.WriteFile(filepath.Join(other, "m.txt"), []byte("m\n"), 0o644)
		commitAll(t, other, "m")
		gitIn(t, other, "push", "-q", "origin", "main")
	}
	return clone, env, advance
}

func TestUpdatePlansWithoutApplyAndAppliesWithIt(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	clone, env, advance := updateRepo(t)
	advance()
	head := func() string {
		out, _ := runIn(t, bin, clone, env, "version")
		_ = out
		cmd := exec.Command("git", "rev-parse", "HEAD")
		cmd.Dir = clone
		b, _ := cmd.Output()
		return string(b)
	}
	before := head()
	out, err := runIn(t, bin, clone, env, "update", "-fetch")
	if err != nil || !strings.Contains(out, "nothing changed") || !strings.Contains(out, "git rebase") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if head() != before {
		t.Fatal("a plan must not move HEAD")
	}
	out, err = runIn(t, bin, clone, env, "update", "-apply")
	if err != nil || !strings.Contains(out, "not pushed") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if head() == before {
		t.Fatal("-apply must rebase")
	}
	if out, err := runIn(t, bin, clone, env, "update", "-push"); err == nil || !strings.Contains(out, "-push needs -apply") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

// prRepo is a feature branch with a spec, pushed, with gates trusted and
// stamped, and a gh that records `pr create` calls.
func prRepo(t *testing.T, cfg string) (repo string, env []string, ghLog string) {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", origin)
	repo = filepath.Join(root, "clone")
	gitIn(t, root, "clone", "-q", origin, repo)
	_, env = firstUseEnv(t)
	env = withIdentity(env)
	env = append(env, "SPECSYNC_TRUST_FILE="+filepath.Join(t.TempDir(), "trust.json"))
	gitIn(t, repo, "checkout", "-q", "-b", "main")
	os.MkdirAll(filepath.Join(repo, "openspec", "changes", "add-x"), 0o755)
	os.WriteFile(filepath.Join(repo, "openspec", "specsync.yml"), []byte(cfg), 0o644)
	os.WriteFile(filepath.Join(repo, "openspec", "changes", "add-x", "proposal.md"), []byte("# Add x\n\n## Why\n\nBecause.\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "openspec", "changes", "add-x", "tasks.md"), []byte("- [x] 1.1 a\n"), 0o644)
	commitAll(t, repo, "base")
	gitIn(t, repo, "push", "-q", "-u", "origin", "main")
	gitIn(t, repo, "remote", "set-head", "origin", "main")
	gitIn(t, repo, "checkout", "-q", "-b", "feat/add-x")
	os.WriteFile(filepath.Join(repo, "x.txt"), []byte("x\n"), 0o644)
	commitAll(t, repo, "work")
	gitIn(t, repo, "push", "-q", "-u", "origin", "feat/add-x")

	ghLog = filepath.Join(t.TempDir(), "gh.log")
	bin := t.TempDir()
	stub := "#!/bin/sh\necho \"$@\" >> " + ghLog + "\ncase \"$1 $2\" in\n  \"pr create\") cat >/dev/null; echo https://github.com/acme/app/pull/9 ;;\n  \"pr list\") echo '[]' ;;\n  *) echo '[]' ;;\nesac\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o755)
	env = append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return repo, env, ghLog
}

func TestPrPrepFailsNamingTheGatesStep(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := prRepo(t, "gates:\n  - {name: t, run: \"true\"}\n")
	out, err := runIn(t, bin, repo, env, "pr", "prep")
	if err == nil || !strings.Contains(out, "gates") || !strings.Contains(out, "specsync gates") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	runIn(t, bin, repo, env, "trust", "-yes")
	if out, err := runIn(t, bin, repo, env, "gates"); err != nil {
		t.Fatalf("gates: %v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "prep")
	if err != nil || !strings.Contains(out, "ready") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestPrOpenRefusesMissingConfirmationsAndListsThem(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "pr:\n  confirm: [tests-run, manual-test]\n")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-confirm", "tests-run")
	if err == nil || !strings.Contains(out, "manual-test") || strings.Contains(out, "missing confirmation: tests-run") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("nothing may be created without every confirmation")
	}
}

func TestPrOpenDryRunShowsTheBodyAndCreatesNothing(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-dry-run")
	if err != nil || !strings.Contains(out, "DRY RUN") || !strings.Contains(out, "Add x") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("a dry run must not create anything")
	}
}

func TestPrOpenCreatesOnceEverythingHoldsAndRefusesWhenPrepFails(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "pr:\n  confirm: [tests-run]\n")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-confirm", "tests-run")
	if err != nil || !strings.Contains(out, "pull/9") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	b, _ := os.ReadFile(ghLog)
	if !strings.Contains(string(b), "pr create") || !strings.Contains(string(b), "--head feat/add-x") || !strings.Contains(string(b), "--base main") {
		t.Fatalf("gh calls: %s", b)
	}
	os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("d\n"), 0o644)
	out, err = runIn(t, bin, repo, env, "pr", "open", "-confirm", "tests-run")
	if err == nil || !strings.Contains(out, "uncommitted") {
		t.Fatalf("a failing prep must stop open: err=%v\n%s", err, out)
	}
}

func TestPrOpenRefusesAnUnpushedBranch(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	os.WriteFile(filepath.Join(repo, "y.txt"), []byte("y\n"), 0o644)
	commitAll(t, repo, "more")
	out, err := runIn(t, bin, repo, env, "pr", "open")
	if err == nil || !strings.Contains(out, "push") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("an unpushed branch must not be opened")
	}
}

func TestPrNeedsAKnownVerb(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := prRepo(t, "flow: minimal\n")
	if out, err := runIn(t, bin, repo, env, "pr", "merge"); err == nil || !strings.Contains(out, "prep or open") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func startRepoCLI(t *testing.T, cfg string) (repo string, env []string) {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", origin)
	repo = filepath.Join(root, "clone")
	gitIn(t, root, "clone", "-q", origin, repo)
	_, env = firstUseEnv(t)
	env = withIdentity(env)
	env = append(env, "SPECSYNC_TRUST_FILE="+filepath.Join(t.TempDir(), "trust.json"))
	gitIn(t, repo, "checkout", "-q", "-b", "main")
	os.MkdirAll(filepath.Join(repo, "openspec", "changes", "add-x"), 0o755)
	os.WriteFile(filepath.Join(repo, "openspec", "specsync.yml"), []byte(cfg), 0o644)
	os.WriteFile(filepath.Join(repo, "openspec", "changes", "add-x", "proposal.md"), []byte("# Add x\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "openspec", "changes", "add-x", "tasks.md"), []byte("- [ ] 1.1 a\n"), 0o644)
	commitAll(t, repo, "base")
	gitIn(t, repo, "push", "-q", "-u", "origin", "main")
	gitIn(t, repo, "remote", "set-head", "origin", "main")
	return repo, env
}

func TestStartCreatesThenReusesAndDryRunCreatesNothing(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	out, err := runIn(t, bin, repo, env, "start", "add-x", "-dry-run")
	if err != nil || !strings.Contains(out, "DRY RUN") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(repo), "wt")); statErr == nil {
		t.Fatal("a dry run must create nothing")
	}
	out, err = runIn(t, bin, repo, env, "start", "add-x")
	if err != nil || !strings.Contains(out, "created") || !strings.Contains(out, "feat/add-x") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "start", "add-x")
	if err != nil || !strings.Contains(out, "already has a worktree") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if out, err := runIn(t, bin, repo, env, "start", "nope"); err == nil || !strings.Contains(out, "no change matches") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestStartRefusesALiveSessionFromTheProvider(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	if out, err := runIn(t, bin, repo, env, "start", "add-x"); err != nil {
		t.Fatalf("start: %v\n%s", err, out)
	}
	wt := filepath.Join(filepath.Dir(repo), "wt", "clone-add-x")
	env = append(env, `SPECSYNC_SESSIONS_CMD=printf '[{"cwd":"`+wt+`","id":"s-9","name":"mid-task"}]'`)
	out, err := runIn(t, bin, repo, env, "start", "add-x")
	if err == nil || !strings.Contains(out, "s-9") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func newEnv(t *testing.T, issues string) (repo string, env []string) {
	t.Helper()
	repo, env = waysRepo(t, "flow: minimal\n")
	bin := t.TempDir()
	stub := "#!/bin/sh\ncase \"$1 $2\" in\n  \"issue list\") echo '" + issues + "' ;;\n  *) echo '[]' ;;\nesac\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o755)
	return repo, append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestNewShowsDuplicatesFirstAndCreatesNothingUnlessAnyway(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := newEnv(t, `[{"number":12,"title":"Retry the sync of issues","url":"https://github.com/acme/app/issues/12"}]`)
	out, err := runIn(t, bin, repo, env, "new", "Add a retry to the sync of issues")
	if err == nil || !strings.Contains(out, "#12") || !strings.Contains(out, "nothing created") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "openspec", "changes", "add-a-retry-to-the-sync-of-issues")); statErr == nil {
		t.Fatal("nothing may be created when duplicates are shown")
	}
	out, err = runIn(t, bin, repo, env, "new", "Add a retry to the sync of issues", "-anyway")
	if err != nil || !strings.Contains(out, "issue was not created") || !strings.Contains(out, "## Why") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "openspec", "changes", "add-a-retry-to-the-sync-of-issues", "proposal.md")); statErr != nil {
		t.Fatal("the change must exist locally")
	}
}

func TestNewDryRunAndNoOpenspecCreateNothing(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := newEnv(t, `[]`)
	out, err := runIn(t, bin, repo, env, "new", "Brand new thing", "-dry-run")
	if err != nil || !strings.Contains(out, "DRY RUN") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "openspec", "changes", "brand-new-thing")); statErr == nil {
		t.Fatal("dry run created a change")
	}
	bare, benv := firstUseEnv(t)
	out, err = runIn(t, bin, bare, benv, "new", "Brand new thing")
	if err == nil || !strings.Contains(out, "specsync init") {
		t.Fatalf("a repo with no openspec/ must be pointed at init: err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(bare, "openspec")); statErr == nil {
		t.Fatal("new must not create openspec/")
	}
}

func parkRepo(t *testing.T) (repo string, env []string, change string) {
	t.Helper()
	repo, env = waysRepo(t, "flow: minimal\n")
	env = withIdentity(env)
	change = filepath.Join(repo, "openspec", "changes", "add-x")
	os.MkdirAll(change, 0o755)
	os.WriteFile(filepath.Join(change, "proposal.md"), []byte("# Add x\n"), 0o644)
	os.WriteFile(filepath.Join(change, "tasks.md"), []byte("- [ ] 1.1 a\n"), 0o644)
	gitIn(t, repo, "checkout", "-q", "-b", "feat/add-x")
	commitAll(t, repo, "spec")
	return repo, env, change
}

func TestParkNeverCommitsStrayUntrackedFilesInTheChangeFolder(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, change := parkRepo(t)
	os.WriteFile(filepath.Join(change, "notes.env"), []byte("TOKEN=abc\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "park", "-m", "pausing")
	if err != nil {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if st := gitStatus(t, repo); st != "?? openspec/changes/add-x/notes.env" {
		t.Fatalf("only the stray file may remain, untracked: %q", st)
	}
	show := exec.Command("git", "show", "--name-only", "--format=", "HEAD")
	show.Dir = repo
	b, _ := show.Output()
	if strings.Contains(string(b), "notes.env") || !strings.Contains(string(b), "discoveries.md") {
		t.Fatalf("park may commit only what it wrote:\n%s", b)
	}
}

func TestParkRefusalChangesNothingOnDisk(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, change := parkRepo(t)
	os.WriteFile(filepath.Join(repo, ".env.local"), []byte("A=1\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "park", "-m", "pausing", "-add", ".env.local")
	if err == nil || !strings.Contains(out, ".env.local") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(change, "discoveries.md")); statErr == nil {
		t.Fatal("a refused park must not write the note")
	}
	if _, statErr := os.Stat(filepath.Join(change, ".specsync", "metadata.json")); statErr == nil {
		t.Fatal("a refused park must not write the stage")
	}
}

func TestPrOpenOversizedIsWaivedOnlyForARealOverBudgetResult(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	os.WriteFile(filepath.Join(repo, "y.txt"), []byte("y\n"), 0o644)
	commitAll(t, repo, "more")
	gitIn(t, repo, "push", "-q")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-budget", "commits=1")
	if err == nil || !strings.Contains(out, "over budget") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-budget", "commits=abc", "-confirm", "oversized")
	if err == nil || !strings.Contains(out, "size") {
		t.Fatalf("a budget error must not be waived: err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("nothing may be created yet")
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-budget", "commits=1", "-confirm", "oversized")
	if err != nil || !strings.Contains(out, "pull/9") {
		t.Fatalf("a real oversized result is waived by -confirm oversized: err=%v\n%s", err, out)
	}
}

func TestPrFlagsWorkInAnyPosition(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "pr:\n  confirm: [tests-run]\n")
	out, err := runIn(t, bin, repo, env, "pr", "-dry-run", "-confirm", "tests-run", "open")
	if err != nil || !strings.Contains(out, "DRY RUN") {
		t.Fatalf("flags before the verb: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-confirm", "tests-run", "-dry-run")
	if err != nil || !strings.Contains(out, "DRY RUN") {
		t.Fatalf("flags after the verb: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "prep", "-json")
	if err != nil || !strings.Contains(out, `"passed"`) {
		t.Fatalf("prep -json: err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("dry runs create nothing")
	}
	if out, err := runIn(t, bin, repo, env, "pr", "open", "prep"); err == nil || !strings.Contains(out, "prep or open") {
		t.Fatalf("two verbs are an error: err=%v\n%s", err, out)
	}
}

func TestNewYesRefusesWhileThePlaceholdersRemainAndNeverCreatesTheIssueFromThem(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := newEnv(t, `[]`)
	ghLog := filepath.Join(t.TempDir(), "gh.log")
	stub := "#!/bin/sh\necho \"$@\" >> " + ghLog + "\necho '[]'\n"
	bindir := t.TempDir()
	os.WriteFile(filepath.Join(bindir, "gh"), []byte(stub), 0o755)
	env = append(env, "PATH="+bindir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := runIn(t, bin, repo, env, "new", "Brand new thing", "-yes")
	if err == nil || !strings.Contains(out, "placeholder") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "issue create") {
		t.Fatal("no issue may be created from the template text")
	}
	if _, statErr := os.Stat(filepath.Join(repo, "openspec", "changes", "brand-new-thing", "proposal.md")); statErr != nil {
		t.Fatal("the change is scaffolded so it can be edited")
	}
	out, err = runIn(t, bin, repo, env, "new", "Brand new thing", "-yes")
	if err == nil || !strings.Contains(out, "placeholder") {
		t.Fatalf("a second -yes on the unedited change is still refused: err=%v\n%s", err, out)
	}
	p := filepath.Join(repo, "openspec", "changes", "brand-new-thing", "proposal.md")
	os.WriteFile(p, []byte("# Brand new thing\n\n## Why\n\nIt is missing.\n\n## What\n\n- Add it.\n\n## Out of scope\n\n- More.\n"), 0o644)
	out, _ = runIn(t, bin, repo, env, "new", "Brand new thing", "-yes")
	if strings.Contains(out, "placeholder") {
		t.Fatalf("an edited proposal passes the check:\n%s", out)
	}
}

func TestUpdateTreatsAnUnknownRequestStateAsUnderReview(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	clone, env, advance := updateRepo(t)
	advance()
	failing := t.TempDir()
	os.WriteFile(filepath.Join(failing, "gh"), []byte("#!/bin/sh\necho gh unavailable >&2\nexit 1\n"), 0o755)
	env = append(env, "PATH="+failing+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := runIn(t, bin, clone, env, "update", "-fetch")
	if err != nil || !strings.Contains(out, "git merge") || strings.Contains(out, "git rebase") {
		t.Fatalf("an unknown request state means merge, never a rewrite: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, clone, env, "update", "-apply", "-push")
	if err == nil || !strings.Contains(out, "-push-to-request") {
		t.Fatalf("a push with an unknown request state needs explicit confirmation: err=%v\n%s", err, out)
	}
	head := exec.Command("git", "rev-list", "--count", "--merges", "origin/main..HEAD")
	head.Dir = clone
	if b, _ := head.Output(); strings.TrimSpace(string(b)) != "0" {
		t.Fatal("the refused push must not have applied the update first")
	}
}

func TestSaveDryRunPrintsOnlyTheRefusalWhenAGuardFails(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "flow: minimal\n")
	env = withIdentity(env)
	commitAll(t, repo, "config")
	os.WriteFile(filepath.Join(repo, ".env.local"), []byte("A=1\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "save", "-m", "x", "-add", ".env.local", "-dry-run")
	if err == nil || strings.Contains(out, "would commit") || !strings.Contains(out, "refusing") {
		t.Fatalf("a refused dry run shows the refusal alone: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "save", "-m", "x", "-add", ".env.local", "-dry-run", "-json")
	if err == nil || strings.Contains(out, `"files"`) || !strings.Contains(out, `"error"`) {
		t.Fatalf("json carries an error object and no plan: err=%v\n%s", err, out)
	}
}

func TestSaveSyncRunsADryRunFirstAndCreatesANewIssueOnlyWithYes(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := parkRepo(t)
	ghLog := filepath.Join(t.TempDir(), "gh.log")
	bindir := t.TempDir()
	stub := "#!/bin/sh\necho \"$@\" >> " + ghLog + "\ncase \"$1 $2\" in\n  \"issue create\") echo https://github.com/acme/app/issues/31 ;;\n  \"repo view\") echo acme/app ;;\n  \"issue list\") echo '[]' ;;\n  *) echo '[]' ;;\nesac\n"
	os.WriteFile(filepath.Join(bindir, "gh"), []byte(stub), 0o755)
	env = append(env, "PATH="+bindir+string(os.PathListSeparator)+os.Getenv("PATH"))
	os.WriteFile(filepath.Join(repo, "z.txt"), []byte("z\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "save", "-m", "work", "-add", "z.txt", "-sync", "-openspec", filepath.Join(repo, "openspec"))
	if err != nil || !strings.Contains(out, "DRY RUN") || !strings.Contains(out, "-yes") {
		t.Fatalf("the sync must be previewed and a new issue held back: err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "issue create") {
		t.Fatalf("a new issue must not be created without -yes:\n%s", b)
	}
	os.WriteFile(filepath.Join(repo, "w.txt"), []byte("w\n"), 0o644)
	out, err = runIn(t, bin, repo, env, "save", "-m", "work 2", "-add", "w.txt", "-sync", "-yes", "-openspec", filepath.Join(repo, "openspec"))
	if err != nil {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); !strings.Contains(string(b), "issue create") {
		t.Fatalf("-sync -yes creates the issue:\n%s\n%s", b, out)
	}
}

func TestSaveParkAndGatesFromASubdirectoryUseTheRepoConfig(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "save:\n  forbid_trailers: [Co-Authored-By]\ngates:\n  - {name: g, run: \"touch gate-ran\"}\npr:\n  confirm: [tests-run]\n")
	env = withIdentity(env)
	os.MkdirAll(filepath.Join(repo, "sub"), 0o755)
	commitAll(t, repo, "config")
	runIn(t, bin, repo, env, "trust", "-yes")
	sub := filepath.Join(repo, "sub")
	os.WriteFile(filepath.Join(repo, "openspec", "specsync.yml"), []byte(readFile(t, filepath.Join(repo, "openspec", "specsync.yml"))+"# edit\n"), 0o644)
	out, err := runIn(t, bin, sub, env, "save", "-m", "x\n\nCo-Authored-By: A <a@example.com>")
	if err == nil || !strings.Contains(out, "Co-Authored-By") {
		t.Fatalf("the forbidden trailer from the repo config must apply from a subdirectory: err=%v\n%s", err, out)
	}
	gitIn(t, repo, "checkout", "-q", "--", "openspec/specsync.yml")
	out, err = runIn(t, bin, sub, env, "gates")
	if err != nil || !strings.Contains(out, "passed") {
		t.Fatalf("gates from a subdirectory: err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "gate-ran")); statErr != nil {
		t.Fatal("the configured gate must have run")
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPrOpenFromASubdirectoryStillRequiresTheConfiguredConfirmations(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "pr:\n  confirm: [tests-run]\n")
	sub := filepath.Join(repo, "sub")
	os.MkdirAll(sub, 0o755)
	out, err := runIn(t, bin, sub, env, "pr", "open", "-confirm", "tasks")
	if err == nil || !strings.Contains(out, "tests-run") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("nothing may be created")
	}
}

func TestParkRefusesASecretInTheMessageBeforeWritingAnything(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, change := parkRepo(t)
	out, err := runIn(t, bin, repo, env, "park", "-m", "pausing ghp_"+strings.Repeat("a", 36))
	if err == nil || !strings.Contains(out, "message") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(change, "discoveries.md")); statErr == nil {
		t.Fatal("nothing may be written when a guard refuses")
	}
}

func TestPrOpenFetchesTheBaseAndMeasuresAgainstIt(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	origin := exec.Command("git", "remote", "get-url", "origin")
	origin.Dir = repo
	url, _ := origin.Output()
	other := filepath.Join(t.TempDir(), "other")
	gitIn(t, filepath.Dir(other), "clone", "-q", strings.TrimSpace(string(url)), other)
	os.WriteFile(filepath.Join(other, "m.txt"), []byte("m\n"), 0o644)
	commitAll(t, other, "m")
	gitIn(t, other, "push", "-q", "origin", "main")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-base", "main")
	if err == nil || !strings.Contains(out, "behind") {
		t.Fatalf("the base must be fetched first so a stale branch is caught: err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("a branch behind the fetched base must not be opened")
	}
}

func TestPrOpenBlocksOnASkippedCheckItCannotMeasureUnlessNamed(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	gitIn(t, repo, "remote", "set-head", "origin", "-d")
	out, err := runIn(t, bin, repo, env, "pr", "open")
	if err == nil || !strings.Contains(out, "-confirm fresh") || !strings.Contains(out, "-confirm size") {
		t.Fatalf("an unmeasurable base must block and name the checks to acknowledge: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-confirm", "fresh", "-confirm", "size")
	if err == nil || !strings.Contains(out, "-base") {
		t.Fatalf("acknowledged, it still cannot open without a base: err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("nothing may be created")
	}
}

func TestUpdateForcePushNeedsTheLeaseFlag(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	clone, env, advance := updateRepo(t)
	gitIn(t, clone, "push", "-q", "-u", "origin", "feature")
	advance()
	out, err := runIn(t, bin, clone, env, "update", "-fetch")
	if err != nil || !strings.Contains(out, "rewrites pushed history") || !strings.Contains(out, "-force-with-lease") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	rev := func() string {
		c := exec.Command("git", "rev-parse", "HEAD")
		c.Dir = clone
		b, _ := c.Output()
		return string(b)
	}
	before := rev()
	out, err = runIn(t, bin, clone, env, "update", "-apply", "-push")
	if err == nil || !strings.Contains(out, "-force-with-lease") || rev() != before {
		t.Fatalf("a publish of rewritten history needs the flag and changes nothing without it: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, clone, env, "update", "-apply", "-push", "-force-with-lease")
	if err != nil || !strings.Contains(out, "pushed") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestSaveAllowOverridesAReviewedFalsePositiveAndSaysSo(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "flow: minimal\n")
	env = withIdentity(env)
	commitAll(t, repo, "config")
	os.WriteFile(filepath.Join(repo, ".env.local"), []byte("A=1\n"), 0o644)
	if out, err := runIn(t, bin, repo, env, "save", "-m", "x", "-add", ".env.local"); err == nil {
		t.Fatalf("must be refused first:\n%s", out)
	}
	out, err := runIn(t, bin, repo, env, "save", "-m", "x", "-add", ".env.local", "-allow", ".env.local")
	if err != nil || !strings.Contains(out, "allowed") || !strings.Contains(out, ".env.local") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestOpenRequestLookupFallsBackToADirectQueryWhenTheListingIsTruncated(t *testing.T) {
	set := specsync.ChangeRequestSet{Truncated: true}
	direct := func(context.Context, string) (specsync.ChangeRequest, error) {
		return specsync.ChangeRequest{Number: 7}, nil
	}
	if r, err := openRequestFrom(context.Background(), set, "feat/x", direct); err != nil || r.Number != 7 {
		t.Fatalf("a truncated listing without a match asks directly: %d %v", r.Number, err)
	}
	failing := func(context.Context, string) (specsync.ChangeRequest, error) {
		return specsync.ChangeRequest{}, errors.New("gh down")
	}
	if _, err := openRequestFrom(context.Background(), set, "feat/x", failing); err == nil {
		t.Fatal("when the direct query fails too the state is unknown, not zero")
	}
	set.Truncated = false
	if r, err := openRequestFrom(context.Background(), set, "feat/x", failing); err != nil || r.Number != 0 {
		t.Fatalf("a complete listing with no match is a real zero: %d %v", r.Number, err)
	}
	set = specsync.ChangeRequestSet{Truncated: true, Requests: []specsync.ChangeRequest{{Number: 3, State: "open", Branch: "feat/x", URL: "u"}}}
	if r, err := openRequestFrom(context.Background(), set, "feat/x", failing); err != nil || r.Number != 3 || r.URL != "u" {
		t.Fatalf("a match needs no second query: %+v %v", r, err)
	}
}

func TestPrOpenNeedsConfirmOversizedForAnyLoosenedBudgetOrExclude(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	for _, flags := range [][]string{{"-budget", "files=0"}, {"-exclude", "*.txt"}} {
		out, err := runIn(t, bin, repo, env, append([]string{"pr", "open"}, flags...)...)
		if err == nil || !strings.Contains(out, "budget overridden") || !strings.Contains(out, "-confirm oversized") {
			t.Fatalf("%v: err=%v\n%s", flags, err, out)
		}
	}
	out, err := runIn(t, bin, repo, env, "pr", "prep", "-budget", "files=0")
	if err != nil || !strings.Contains(out, "budget overridden: -budget files=0") {
		t.Fatalf("prep shows the override without failing: err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("nothing may be created without the acknowledgement")
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-budget", "files=0", "-confirm", "oversized")
	if err != nil || !strings.Contains(out, "pull/9") {
		t.Fatalf("acknowledged: err=%v\n%s", err, out)
	}
}

func TestPrOpenBlocksWhenNoChangeCanBeFoundUnlessTasksIsAcknowledged(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	gitIn(t, repo, "branch", "-m", "wip-stuff")
	gitIn(t, repo, "push", "-q", "-u", "origin", "wip-stuff")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-title", "Add x", "-body-file", filepath.Join(repo, "x.txt"))
	if err == nil || !strings.Contains(out, "-confirm tasks") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-title", "Add x", "-body-file", filepath.Join(repo, "x.txt"), "-confirm", "tasks")
	if err != nil || !strings.Contains(out, "pull/9") {
		t.Fatalf("acknowledged: err=%v\n%s", err, out)
	}
	_ = ghLog
}

func TestPrBaseIsValidatedBeforeAnyGitCommandSeesIt(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	marker := filepath.Join(t.TempDir(), "pwned")
	for _, base := range []string{"--upload-pack=touch " + marker, "bad name", "-x", "a..b"} {
		out, err := runIn(t, bin, repo, env, "pr", "open", "-base="+base)
		if err == nil || !strings.Contains(out, "base") {
			t.Fatalf("%q must be rejected: err=%v\n%s", base, err, out)
		}
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("a base name must never reach git as an option")
	}
	if b, _ := os.ReadFile(ghLog); strings.Contains(string(b), "pr create") {
		t.Fatal("nothing may be created")
	}
}

func TestNewYesRefusesWhenTheDuplicateSearchFailedUnlessAnyway(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "flow: minimal\n")
	failing := t.TempDir()
	os.WriteFile(filepath.Join(failing, "gh"), []byte("#!/bin/sh\necho offline >&2\nexit 1\n"), 0o755)
	env = append(env, "PATH="+failing+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := runIn(t, bin, repo, env, "new", "Brand new thing", "-yes")
	if err == nil || !strings.Contains(out, "-anyway") || !strings.Contains(out, "duplicate") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "openspec", "changes", "brand-new-thing")); statErr == nil {
		t.Fatal("a refused -yes must create nothing")
	}
	out, err = runIn(t, bin, repo, env, "new", "Brand new thing")
	if err != nil || !strings.Contains(out, "created openspec/changes/brand-new-thing") {
		t.Fatalf("without -yes the scaffold is fine: err=%v\n%s", err, out)
	}
}

func TestStartIssueFormsAreExactAndASlugEndingInDigitsIsOnlyASlug(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	other := filepath.Join(repo, "openspec", "changes", "add-retry-2")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(other, "proposal.md"), []byte("# Add retry 2\n"), 0o644)
	os.WriteFile(filepath.Join(other, "tasks.md"), []byte("- [ ] 1.1 a\n"), 0o644)
	linked := filepath.Join(repo, "openspec", "changes", "add-x", ".specsync")
	os.MkdirAll(linked, 0o755)
	os.WriteFile(filepath.Join(linked, "refs.json"), []byte(`{"github":{"provider":"github","id":"2","url":"https://github.com/acme/app/issues/2"}}`), 0o644)
	commitAll(t, repo, "more")
	out, err := runIn(t, bin, repo, env, "start", "add-retry-2", "-dry-run")
	if err != nil || !strings.Contains(out, "clone-add-retry-2") {
		t.Fatalf("a slug ending in digits resolves as a slug: err=%v\n%s", err, out)
	}
	for _, ref := range []string{"2", "#2", "acme/app#2", "https://github.com/acme/app/issues/2"} {
		out, err := runIn(t, bin, repo, env, "start", ref, "-dry-run")
		if err != nil || !strings.Contains(out, "clone-add-x") {
			t.Fatalf("%s should find the change linked to issue 2: err=%v\n%s", ref, err, out)
		}
	}
	if out, err := runIn(t, bin, repo, env, "start", "some-slug-2", "-dry-run"); err == nil || !strings.Contains(out, "no change matches") {
		t.Fatalf("a non-existent slug ending in digits must not be read as an issue: err=%v\n%s", err, out)
	}
}

func TestParkWorksFromASubdirectoryAndCommitsItsFiles(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := parkRepo(t)
	sub := filepath.Join(repo, "pkg")
	os.MkdirAll(sub, 0o755)
	out, err := runIn(t, bin, sub, env, "park", "-m", "from a subdirectory", "-change", "add-x", "-openspec", filepath.Join(repo, "openspec"))
	if err != nil {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if st := gitStatus(t, repo); st != "?? pkg/" && st != "" {
		t.Fatalf("park must commit the stage and note it wrote even from a subdirectory: %q", st)
	}
	show := exec.Command("git", "show", "--name-only", "--format=", "HEAD")
	show.Dir = repo
	b, _ := show.Output()
	if !strings.Contains(string(b), "openspec/changes/add-x/discoveries.md") {
		t.Fatalf("the note must be in the park commit:\n%s", b)
	}
}

func TestParkRestoresBothFilesWhenTheFinalSaveFails(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, change := parkRepo(t)
	note := filepath.Join(change, "discoveries.md")
	os.WriteFile(note, []byte("- earlier note\n"), 0o644)
	commitAll(t, repo, "notes")
	hook := filepath.Join(repo, ".git", "hooks", "pre-commit")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755)
	out, err := runIn(t, bin, repo, env, "park", "-m", "pausing")
	if err == nil {
		t.Fatalf("the failing hook must fail park:\n%s", out)
	}
	if got := readFile(t, note); got != "- earlier note\n" {
		t.Fatalf("the previous note must be restored, got %q", got)
	}
	if _, statErr := os.Stat(filepath.Join(change, ".specsync", "metadata.json")); statErr == nil {
		t.Fatal("the stage file that did not exist before must be removed again")
	}
	if st := gitStatus(t, repo); st != "" {
		t.Fatalf("park must leave the tree as it found it: %q", st)
	}
}

func TestParkRejectsSyncAndYesInsteadOfIgnoringThem(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, change := parkRepo(t)
	for _, flag := range []string{"-sync", "-yes"} {
		out, err := runIn(t, bin, repo, env, "park", "-m", "x", flag)
		if err == nil || !strings.Contains(out, "not defined") {
			t.Fatalf("%s: err=%v\n%s", flag, err, out)
		}
	}
	if _, statErr := os.Stat(filepath.Join(change, "discoveries.md")); statErr == nil {
		t.Fatal("nothing may be written on a bad flag")
	}
}

// ghIssueStub puts a gh first on PATH whose `issue view` returns one issue.
func ghIssueStub(t *testing.T, env []string, issueJSON string) []string {
	t.Helper()
	bin := t.TempDir()
	stub := "#!/bin/sh\ncase \"$1 $2\" in\n  \"issue view\") echo '" + issueJSON + "' ;;\n  *) echo '[]' ;;\nesac\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o755)
	return append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func linkAddX(t *testing.T, repo string) {
	t.Helper()
	linked := filepath.Join(repo, "openspec", "changes", "add-x", ".specsync")
	os.MkdirAll(linked, 0o755)
	os.WriteFile(filepath.Join(linked, "refs.json"), []byte(`{"github":{"provider":"github","id":"2","url":"https://github.com/acme/app/issues/2"}}`), 0o644)
}

func TestStartRefusesAClosedIssueAndCreatesNothing(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	linkAddX(t, repo)
	env = ghIssueStub(t, env, `{"number":2,"url":"https://github.com/acme/app/issues/2","title":"Add x","body":"","state":"CLOSED","labels":[]}`)
	for _, ref := range []string{"2", "add-x"} {
		out, err := runIn(t, bin, repo, env, "start", ref)
		if err == nil || !strings.Contains(out, "closed") {
			t.Fatalf("start %s: want a refusal, err=%v\n%s", ref, err, out)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(repo), "wt")); err == nil {
		t.Fatal("a refused start must create no worktree")
	}
	if b, _ := exec.Command("git", "-C", repo, "branch", "--list", "*add-x*").Output(); len(b) > 0 {
		t.Fatalf("a refused start must create no branch: %s", b)
	}
	if out, err := runIn(t, bin, repo, env, "start", "2", "-force", "-dry-run"); err != nil {
		t.Fatalf("-force starts it: %v\n%s", err, out)
	}
}

func TestStartBranchTypeFollowsTheIssueUnlessTypeIsGiven(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	linkAddX(t, repo)
	env = ghIssueStub(t, env, `{"number":2,"url":"https://github.com/acme/app/issues/2","title":"Add x","body":"","state":"OPEN","labels":[{"name":"bug"}]}`)
	out, err := runIn(t, bin, repo, env, "start", "2", "-dry-run")
	if err != nil || !strings.Contains(out, "fix/2-add-x") {
		t.Fatalf("a bug issue starts a fix branch: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "start", "2", "-type", "feat", "-dry-run")
	if err != nil || !strings.Contains(out, "feat/2-add-x") {
		t.Fatalf("an explicit -type feat wins: err=%v\n%s", err, out)
	}
}

func TestPullWorktreeRefusesAClosedIssueAndInfersTheType(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	closed := ghIssueStub(t, env, `{"number":9,"url":"https://github.com/acme/app/issues/9","title":"Fix the header","body":"","state":"CLOSED","labels":[]}`)
	if out, err := runIn(t, bin, repo, closed, "pull", "-issue", "9", "-worktree", "-repo", "acme/app"); err == nil || !strings.Contains(out, "closed") {
		t.Fatalf("want a refusal, err=%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(repo), "wt")); err == nil {
		t.Fatal("a refused pull -worktree must create no worktree")
	}
	open := ghIssueStub(t, env, `{"number":9,"url":"https://github.com/acme/app/issues/9","title":"Fix the header","body":"","state":"OPEN","labels":[]}`)
	out, err := runIn(t, bin, repo, open, "pull", "-issue", "9", "-worktree", "-repo", "acme/app", "-dry-run")
	if err != nil || !strings.Contains(out, "branch: fix/9") {
		t.Fatalf("a fix title makes a fix branch: err=%v\n%s", err, out)
	}
}

func TestStartWarnsAndGoesOnWhenTheIssueCannotBeRead(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	linkAddX(t, repo)
	pathEnv, _ := fakeGHOnPath(t)
	env = append(env, "PATH="+pathEnv)
	out, err := runIn(t, bin, repo, env, "start", "2", "-dry-run")
	if err != nil || !strings.Contains(out, "could not read issue 2") || !strings.Contains(out, "feat/2-add-x") {
		t.Fatalf("an unreadable issue is warned about, and the default type kept: err=%v\n%s", err, out)
	}
}

func TestPullWorktreeKeepsTheOldLinkedFolderName(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n  path: \"{dir}/{name}\"\n")
	old := filepath.Join(repo, "openspec", "changes", "versikt", ".specsync")
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "refs.json"), []byte(`{"github":{"provider":"github","id":"5","url":"https://github.com/acme/app/issues/5"}}`), 0o644)
	env = ghIssueStub(t, env, `{"number":5,"url":"https://github.com/acme/app/issues/5","title":"Översikt","body":"","state":"OPEN","labels":[]}`)
	out, err := runIn(t, bin, repo, env, "pull", "-issue", "5", "-worktree", "-repo", "acme/app", "-dry-run")
	if err != nil || !strings.Contains(out, "5-versikt") || !strings.Contains(out, "change versikt") {
		t.Fatalf("the worktree and the pull use the old linked name: err=%v\n%s", err, out)
	}
}

func TestPullWorktreeKeepsADerivedNameFromOverwritingAChange(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n  path: \"{dir}/{name}\"\n")
	env = ghIssueStub(t, env, `{"number":7,"url":"https://github.com/acme/app/issues/7","title":"Add x","body":"","state":"OPEN","labels":[]}`)
	out, err := runIn(t, bin, repo, env, "pull", "-issue", "7", "-worktree", "-repo", "acme/app")
	if err != nil {
		t.Fatalf("a taken derived name gets a free one, not an error: %v\n%s", err, out)
	}
	wt := filepath.Join(filepath.Dir(repo), "wt", "7-add-x")
	if b, _ := os.ReadFile(filepath.Join(wt, "openspec", "changes", "add-x", "proposal.md")); string(b) != "# Add x\n" {
		t.Fatalf("the hand-written add-x must be left alone: %q\n%s", b, out)
	}
	if _, err := os.Stat(filepath.Join(wt, "openspec", "changes", "add-x-2", "proposal.md")); err != nil {
		t.Fatalf("the issue is pulled into add-x-2: %v\n%s", err, out)
	}
	if link := gitConfigOut(t, repo, "branch.feat/7-add-x.specsyncChange"); link != "add-x-2" {
		t.Fatalf("the branch is linked to the change the pull made, got %q", link)
	}
}

func TestPullWorktreeMakesTheWorktreeLikeStart(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	marker := filepath.Join(t.TempDir(), "hook-ran")
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n  hooks:\n    - touch "+marker+"\n")
	env = ghIssueStub(t, env, `{"number":9,"url":"https://github.com/acme/app/issues/9","title":"Add the header","body":"","state":"OPEN","labels":[]}`)
	if out, err := runIn(t, bin, repo, env, "pull", "-issue", "9", "-worktree", "-repo", "acme/app"); err == nil || !strings.Contains(out, "trust") {
		t.Fatalf("hooks need trust first, as for start: err=%v\n%s", err, out)
	}
	if out, err := runIn(t, bin, repo, env, "trust", "-yes"); err != nil {
		t.Fatalf("trust: %v\n%s", err, out)
	}
	out, err := runIn(t, bin, repo, env, "pull", "-issue", "9", "-worktree", "-repo", "acme/app", "-type", "fix", "-dry-run")
	if err != nil || !strings.Contains(out, "branch: fix/9-add-the-header") || !strings.Contains(out, "clone-add-the-header") {
		t.Fatalf("-type fix names the branch, the folder follows start: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pull", "-issue", "9", "-worktree", "-repo", "acme/app")
	if err != nil {
		t.Fatalf("pull -worktree: %v\n%s", err, out)
	}
	wt := filepath.Join(filepath.Dir(repo), "wt", "clone-add-the-header")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("the start hook must run in the new worktree:\n%s", out)
	}
	if b, err := exec.Command("git", "-C", wt, "rev-parse", "--abbrev-ref", "@{u}").CombinedOutput(); err == nil {
		t.Fatalf("the branch must have no upstream, got %s", b)
	}
	if _, err := os.Stat(filepath.Join(wt, "openspec", "changes", "add-the-header", "proposal.md")); err != nil {
		t.Fatalf("the pull runs inside the worktree:\n%s", out)
	}
}

func TestStartPullAndSliceStartAgreeOnTheLayout(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	os.WriteFile(filepath.Join(repo, "openspec", "changes", "add-x", "tasks.md"), []byte("## Slice 1: A\ncontract: a\n- [ ] 1.1 a\n"), 0o644)
	commitAll(t, repo, "slices")
	linked := filepath.Join(repo, "openspec", "changes", "add-x", ".specsync")
	os.MkdirAll(linked, 0o755)
	os.WriteFile(filepath.Join(linked, "refs.json"), []byte(`{"github":{"provider":"github","id":"7","url":"https://github.com/acme/app/issues/7"}}`), 0o644)
	for _, labels := range []string{`[]`, `[{"name":"bug"}]`} {
		env := ghIssueStub(t, env, `{"number":7,"url":"https://github.com/acme/app/issues/7","title":"Add x","body":"<!-- specsync:change=add-x -->","state":"OPEN","labels":`+labels+`}`)
		typ := "feat"
		if labels != `[]` {
			typ = "fix"
		}
		path := filepath.Join("wt", "clone-add-x")
		branch := typ + "/7-add-x"
		out, err := runIn(t, bin, repo, env, "start", "add-x", "-dry-run")
		if err != nil || !strings.Contains(out, path+" on branch "+branch) {
			t.Fatalf("start: want %s on %s: err=%v\n%s", path, branch, err, out)
		}
		out, err = runIn(t, bin, repo, env, "pull", "-issue", "7", "-worktree", "-repo", "acme/app", "-dry-run")
		if err != nil || !strings.Contains(out, path+"\n") || !strings.Contains(out, "branch: "+branch) {
			t.Fatalf("pull -worktree: want %s on %s: err=%v\n%s", path, branch, err, out)
		}
		out, err = runIn(t, bin, repo, env, "slice", "start", "-change", "add-x", "-dry-run", "1")
		if err != nil || !strings.Contains(out, branch+"-slice-1") || !strings.Contains(out, path+"-slice-1") {
			t.Fatalf("slice start: want %s-slice-1 on %s-slice-1: err=%v\n%s", path, branch, err, out)
		}
	}
}

func gitConfigOut(t *testing.T, repo, key string) string {
	t.Helper()
	out, _ := exec.Command("git", "-C", repo, "config", key).Output()
	return strings.TrimSpace(string(out))
}

func TestPullWorktreeRerunFindsTheWorktreeAnOlderVersionMade(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := startRepoCLI(t, "worktrees:\n  dir: ../wt\n")
	legacy := filepath.Join(filepath.Dir(repo), "wt", "acme", "app-9")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "feat/9", legacy, "main")
	env = ghIssueStub(t, env, `{"number":9,"url":"https://github.com/acme/app/issues/9","title":"Add the header","body":"","state":"OPEN","labels":[]}`)
	out, err := runIn(t, bin, repo, env, "pull", "-issue", "9", "-worktree", "-repo", "acme/app", "-dry-run")
	if err != nil || !strings.Contains(out, filepath.Join("acme", "app-9")+"\n") || !strings.Contains(out, "branch: feat/9\n") {
		t.Fatalf("a re-run uses the existing worktree: err=%v\n%s", err, out)
	}
}

// plainRepoCLI is a clone with an origin and no openspec/ and no specsync.yml.
func plainRepoCLI(t *testing.T) (repo string, env []string) {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", origin)
	repo = filepath.Join(root, "clone")
	gitIn(t, root, "clone", "-q", origin, repo)
	_, env = firstUseEnv(t)
	env = withIdentity(env)
	env = append(env, "SPECSYNC_TRUST_FILE="+filepath.Join(t.TempDir(), "trust.json"))
	gitIn(t, repo, "checkout", "-q", "-b", "main")
	os.WriteFile(filepath.Join(repo, "README.md"), []byte("x\n"), 0o644)
	commitAll(t, repo, "base")
	gitIn(t, repo, "push", "-q", "-u", "origin", "main")
	gitIn(t, repo, "remote", "set-head", "origin", "main")
	return repo, env
}

func TestFlowVerbsWithoutOpenspecExitZero(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := plainRepoCLI(t)
	// An unrelated openspec/ in a folder above the repository does not count.
	os.MkdirAll(filepath.Join(filepath.Dir(repo), "openspec"), 0o755)
	out, err := runIn(t, bin, repo, env, "workspace", "setup")
	if err != nil || !strings.Contains(out, "no change to setup") {
		t.Fatalf("workspace setup: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr-body")
	if err != nil || !strings.Contains(out, "no change for this branch") {
		t.Fatalf("pr-body: err=%v\n%s", err, out)
	}
	gitIn(t, repo, "checkout", "-q", "-b", "docs/readme")
	os.WriteFile(filepath.Join(repo, "README.md"), []byte("y\n"), 0o644)
	out, err = runIn(t, bin, repo, env, "park", "-m", "halfway through the readme")
	if err != nil || !strings.Contains(out, "commit message only") {
		t.Fatalf("park: err=%v\n%s", err, out)
	}
	if msg, _ := exec.Command("git", "-C", repo, "log", "-1", "--format=%s").Output(); !strings.Contains(string(msg), "park: halfway through the readme") {
		t.Fatalf("the note must be in the commit: %s", msg)
	}
}

func TestAScratchChangeIsFoundFromTheWorktreeStartMade(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := plainRepoCLI(t)
	if out, err := runIn(t, bin, repo, env, "init"); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	change := filepath.Join(repo, "openspec", "changes", "add-x")
	os.MkdirAll(change, 0o755)
	os.WriteFile(filepath.Join(change, "proposal.md"), []byte("# Add x\n"), 0o644)
	os.WriteFile(filepath.Join(change, "tasks.md"), []byte("- [ ] 1.1 a\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "start", "add-x")
	if err != nil || !strings.Contains(out, "created") {
		t.Fatalf("start: err=%v\n%s", err, out)
	}
	wt := filepath.Join(filepath.Dir(repo), "worktrees", "clone-add-x")
	if _, err := os.Stat(filepath.Join(change, "proposal.md")); err != nil {
		t.Fatalf("the change stays in the main checkout: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wt, "openspec")); !os.IsNotExist(err) {
		t.Fatalf("nothing is copied or moved into the worktree: %v", err)
	}
	if out, err := runIn(t, bin, wt, env, "next", "-state=off"); err != nil || !strings.Contains(out, "Next: build") {
		t.Fatalf("next inside the worktree finds the change: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, wt, env, "park", "-m", "x")
	if err != nil || !strings.Contains(out, "add-x set to backlog") {
		t.Fatalf("park inside the worktree finds the change: err=%v\n%s", err, out)
	}
	if notes, _ := os.ReadFile(filepath.Join(change, "discoveries.md")); !strings.Contains(string(notes), "parked: x") {
		t.Fatalf("park writes to the change in the main checkout: %q", notes)
	}
	os.MkdirAll(filepath.Join(change, ".specsync"), 0o755)
	os.WriteFile(filepath.Join(change, ".specsync", "refs.json"), []byte(`{"github":{"provider":"github","id":"2","url":"https://github.com/acme/app/issues/2"}}`), 0o644)
	if out, err := runIn(t, bin, wt, env, "pr-body"); err != nil || !strings.Contains(out, "Part of #2") {
		t.Fatalf("pr-body inside the worktree uses the branch's change: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "start", "add-x")
	if err != nil || !strings.Contains(out, "already has a worktree") || !strings.Contains(out, "clone-add-x") {
		t.Fatalf("a second start reuses the worktree: err=%v\n%s", err, out)
	}
}

func TestNoOpenspecIsJudgedFromTheRepositoryNotTheSubdirectory(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := parkRepo(t)
	sub := filepath.Join(repo, "docs")
	os.MkdirAll(sub, 0o755)
	gitIn(t, repo, "checkout", "-q", "-b", "wip-something")
	if out, err := runIn(t, bin, sub, env, "park", "-m", "x"); err == nil || strings.Contains(out, "commit message only") {
		t.Fatalf("park in a subdirectory of a repo with specs must not take the no-OpenSpec path: err=%v\n%s", err, out)
	}
	if out, err := runIn(t, bin, sub, env, "workspace", "setup"); strings.Contains(out, "no change to setup") {
		t.Fatalf("workspace in a subdirectory of a repo with specs must not skip: err=%v\n%s", err, out)
	}
}

func TestPrBodyWithANamedChangeAndNoOpenspecFails(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := plainRepoCLI(t)
	out, err := runIn(t, bin, repo, env, "pr-body", "-change", "add-x")
	if err == nil || !strings.Contains(out, `change "add-x" not found`) {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestParkPrefersTheBranchLinkStartRecorded(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := parkRepo(t)
	gitIn(t, repo, "checkout", "-q", "-b", "wip-something")
	gitIn(t, repo, "config", "branch.wip-something.specsyncChange", "add-x")
	out, err := runIn(t, bin, repo, env, "park", "-m", "pausing")
	if err != nil || !strings.Contains(out, "add-x set to backlog") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestParkDoesNotTakeAChangeLinkedToAnotherBranch(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := parkRepo(t)
	gitIn(t, repo, "config", "branch.feat/1-add-x.specsyncChange", "add-x")
	gitIn(t, repo, "checkout", "-q", "-b", "docs/add-x")
	out, err := runIn(t, bin, repo, env, "park", "-m", "pausing")
	if err == nil || !strings.Contains(out, "could not tell which change") {
		t.Fatalf("docs/add-x must not match add-x, which feat/1-add-x was started for: err=%v\n%s", err, out)
	}
}

func TestChildCommandsInAWorktreeUseTheMainCheckoutsScratchSpec(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := plainRepoCLI(t)
	if out, err := runIn(t, bin, repo, env, "init"); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	change := filepath.Join(repo, "openspec", "changes", "add-x")
	os.MkdirAll(filepath.Join(change, ".specsync"), 0o755)
	os.WriteFile(filepath.Join(change, "proposal.md"), []byte("# Add x\n\n## Why\n\nBecause.\n"), 0o644)
	os.WriteFile(filepath.Join(change, "tasks.md"), []byte("- [x] 1.1 a\n"), 0o644)
	if out, err := runIn(t, bin, repo, env, "start", "add-x"); err != nil {
		t.Fatalf("start: %v\n%s", err, out)
	}
	os.WriteFile(filepath.Join(change, ".specsync", "refs.json"), []byte(`{"github":{"provider":"github","id":"2","url":"https://github.com/acme/app/issues/2"}}`), 0o644)
	wt := filepath.Join(filepath.Dir(repo), "worktrees", "clone-add-x")
	source := string(filepath.Separator) + filepath.Join(filepath.Base(repo), "openspec") + " (1 changes)"
	os.WriteFile(filepath.Join(wt, "x.txt"), []byte("x\n"), 0o644)
	gitIn(t, wt, "add", "x.txt")
	if out, err := runIn(t, bin, wt, env, "save", "-m", "x", "-sync"); err != nil || !strings.Contains(out, source) {
		t.Fatalf("save -sync syncs the main checkout's change: err=%v\n%s", err, out)
	}
	if out, err := runIn(t, bin, wt, env, "new", "Add x", "-yes", "-anyway"); err != nil || !strings.Contains(out, source) {
		t.Fatalf("new -yes syncs the main checkout's change: err=%v\n%s", err, out)
	}
	gitIn(t, wt, "push", "-q", "-u", "origin", "feat/add-x")
	out, err := runIn(t, bin, wt, env, "pr", "open", "-dry-run")
	if err != nil || !strings.Contains(out, "## Closes") || strings.Contains(out, "no closing reference") {
		t.Fatalf("pr open's body names the change's issue: err=%v\n%s", err, out)
	}
}
