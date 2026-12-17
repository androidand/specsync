package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// withOpenRequest puts a gh first on PATH that lists an open pull request for
// feat/add-x and logs every call to ghLog.
func withOpenRequest(t *testing.T, env []string, ghLog string) []string {
	t.Helper()
	bin := t.TempDir()
	row := `[{"number":5,"url":"https://github.com/acme/app/pull/5","state":"OPEN","headRefName":"feat/add-x"}]`
	stub := "#!/bin/sh\necho \"$@\" >> " + ghLog + "\ncase \"$1 $2\" in\n  \"pr create\") cat >/dev/null; echo https://github.com/acme/app/pull/9 ;;\n  \"pr list\") echo '" + row + "' ;;\n  *) echo '[]' ;;\nesac\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o755)
	return append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func created(t *testing.T, ghLog string) bool {
	t.Helper()
	b, _ := os.ReadFile(ghLog)
	return strings.Contains(string(b), "pr create")
}

func remoteHas(t *testing.T, repo, branch string) bool {
	t.Helper()
	cmd := exec.Command("git", "ls-remote", "--heads", "origin", branch)
	cmd.Dir = repo
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out)) != ""
}

func TestPrPrepFailsOnTheDefaultBranch(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	gitIn(t, repo, "checkout", "-q", "main")
	out, err := runIn(t, bin, repo, env, "pr", "prep", "-change", "add-x")
	if err == nil || !strings.Contains(out, "default branch") || !strings.Contains(out, "not ready") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-change", "add-x", "-push")
	if err == nil || !strings.Contains(out, "default branch") || created(t, ghLog) {
		t.Fatalf("open -push on the default branch pushes and creates nothing: err=%v\n%s", err, out)
	}
}

func TestPrPrepReportsAnOpenRequestAndOpenRefusesASecond(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	env = withOpenRequest(t, env, ghLog)
	out, err := runIn(t, bin, repo, env, "pr", "prep")
	if err != nil || !strings.Contains(out, "https://github.com/acme/app/pull/5") || !strings.Contains(out, "ready") {
		t.Fatalf("an open request is information, not a failure: err=%v\n%s", err, out)
	}
	for _, args := range [][]string{{"pr", "open"}, {"pr", "open", "-push"}} {
		out, err = runIn(t, bin, repo, env, args...)
		if err == nil || !strings.Contains(out, "already open") {
			t.Fatalf("%v: err=%v\n%s", args, err, out)
		}
	}
	if created(t, ghLog) {
		t.Fatal("a second request must not be created")
	}
}

func TestPrPrepValidCheckIsNAWithoutAChangeAndFailsAnInvalidOne(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := prRepo(t, "flow: minimal\n")
	gitIn(t, repo, "branch", "-m", "wip-stuff")
	out, _ := runIn(t, bin, repo, env, "pr", "prep")
	if !strings.Contains(out, "valid") || !strings.Contains(out, "n/a") {
		t.Fatalf("%s", out)
	}
	gitIn(t, repo, "branch", "-m", "feat/add-x")
	os.WriteFile(filepath.Join(repo, "openspec", "changes", "add-x", "specsync.yml"), []byte("kind: nonsense\n"), 0o644)
	commitAll(t, repo, "break the change config")
	out, err := runIn(t, bin, repo, env, "pr", "prep", "-change", "add-x")
	if err == nil || !strings.Contains(out, "fail     valid") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestPrOpenRefusesAForbiddenBodyLineBeforePushingOrCreating(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "pr:\n  forbid_body: [\"^Generated with\"]\n")
	gitIn(t, repo, "checkout", "-q", "-b", "feat/add-x-2")
	body := filepath.Join(t.TempDir(), "body.md")
	os.WriteFile(body, []byte("Adds x.\n\nGenerated with a tool\n"), 0o644)
	out, err := runIn(t, bin, repo, env, "pr", "open", "-change", "add-x", "-push", "-body-file", body)
	if err == nil || !strings.Contains(out, `"Generated with a tool"`) || !strings.Contains(out, "pr.forbid_body") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if created(t, ghLog) || remoteHas(t, repo, "feat/add-x-2") {
		t.Fatal("a refused body must push and create nothing")
	}
}

func TestPrOpenPushPushesANewBranchWithAnUpstreamThenCreates(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	gitIn(t, repo, "checkout", "-q", "-b", "feat/add-x-2")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-change", "add-x")
	if err == nil || !strings.Contains(out, "not pushed") || created(t, ghLog) {
		t.Fatalf("without -push an unpushed branch is refused: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-change", "add-x", "-push", "-dry-run")
	if err != nil || !strings.Contains(out, "would push feat/add-x-2") || remoteHas(t, repo, "feat/add-x-2") || created(t, ghLog) {
		t.Fatalf("a dry run pushes nothing: err=%v\n%s", err, out)
	}
	out, err = runIn(t, bin, repo, env, "pr", "open", "-change", "add-x", "-push")
	if err != nil || !strings.Contains(out, "pushed feat/add-x-2") || !strings.Contains(out, "pull/9") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if !remoteHas(t, repo, "feat/add-x-2") || !created(t, ghLog) {
		t.Fatal("the branch must be pushed and the request created")
	}
	up := exec.Command("git", "rev-parse", "--abbrev-ref", "@{upstream}")
	up.Dir = repo
	if b, err := up.Output(); err != nil || strings.TrimSpace(string(b)) != "origin/feat/add-x-2" {
		t.Fatalf("the push sets the upstream: %s %v", b, err)
	}
}

// withFailingGh puts a gh first on PATH that logs every call to ghLog, creates a
// request on `pr create` and fails every other call.
func withFailingGh(t *testing.T, env []string, ghLog string) []string {
	t.Helper()
	bin := t.TempDir()
	stub := "#!/bin/sh\necho \"$@\" >> " + ghLog + "\ncase \"$1 $2\" in\n  \"pr create\") cat >/dev/null; echo https://github.com/acme/app/pull/9 ;;\n  *) echo offline >&2; exit 1 ;;\nesac\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o755)
	return append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestPrOpenPushWhenTheRequestLookupFailsGivesAHintPrCanFollow(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	env = withFailingGh(t, env, ghLog)
	gitIn(t, repo, "checkout", "-q", "-b", "feat/add-x-2")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-change", "add-x", "-push")
	if err == nil || !strings.Contains(out, "cannot tell whether a pull request is open") || !strings.Contains(out, "pr open without -push") || strings.Contains(out, "pass -push-to-request") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if created(t, ghLog) || remoteHas(t, repo, "feat/add-x-2") {
		t.Fatal("nothing may be pushed or created")
	}
	if b, _ := os.ReadFile(ghLog); strings.Count(string(b), "pr list") != 1 {
		t.Fatalf("the push guards reuse prep's lookup instead of asking again:\n%s", b)
	}
}

func TestPrPrepFailsWhenTheBranchIsItsOwnBase(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, _ := prRepo(t, "flow: minimal\n")
	out, err := runIn(t, bin, repo, env, "pr", "prep", "-base", "feat/add-x")
	if err == nil || !strings.Contains(out, "base of the pull request") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestPrOpenSyncMarksTheChangeInReviewAndReportsAFailedSyncAfterTheRequestExists(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env, ghLog := prRepo(t, "flow: minimal\n")
	out, err := runIn(t, bin, repo, env, "pr", "open", "-sync", "-dry-run")
	if err != nil || !strings.Contains(out, "would then set add-x to in-review") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	meta := filepath.Join(repo, "openspec", "changes", "add-x", ".specsync", "metadata.json")
	if _, statErr := os.Stat(meta); statErr == nil {
		t.Fatal("a dry run sets no stage")
	}
	os.MkdirAll(filepath.Dir(meta), 0o755)
	os.WriteFile(meta, []byte(`{"version":1,"stage":"active"}`+"\n"), 0o644)
	commitAll(t, repo, "track the stage file")
	gitIn(t, repo, "push", "-q")
	env = withFailingGh(t, env, ghLog)
	out, err = runIn(t, bin, repo, env, "pr", "open", "-sync")
	if err == nil || !strings.Contains(out, "pull/9") || !strings.Contains(out, "the pull request was created, but -sync failed") || !created(t, ghLog) {
		t.Fatalf("a failed sync is reported, non-zero, after the request exists: err=%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(meta); !strings.Contains(string(b), `"in-review"`) {
		t.Fatalf("stage not set: %s\n%s", b, out)
	}
	if !strings.Contains(out, "is tracked and now changed") {
		t.Fatalf("a tracked stage file must be called out:\n%s", out)
	}
	if i := strings.Index(out, "pull/9"); i > strings.Index(out, "in-review") {
		t.Fatalf("the stage is set only after the request exists:\n%s", out)
	}
}
