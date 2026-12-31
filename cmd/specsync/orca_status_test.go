package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/androidand/specsync"
)

type recordingOrca struct {
	calls [][]string
	err   error
	out   string
}

func (f *recordingOrca) query(installed bool) orcaQuery {
	return orcaQuery{
		run: func(name string, args ...string) ([]byte, error) {
			f.calls = append(f.calls, append([]string{name}, args...))
			return []byte(f.out), f.err
		},
		lookPath: func(string) (string, error) {
			if installed {
				return "/bin/orca", nil
			}
			return "", errors.New("not found")
		},
		getenv: func(string) string { return "" },
		goos:   "darwin",
	}
}

func projectCfg(t *testing.T, yaml string) specsync.OrcaConfig {
	t.Helper()
	w, issues := specsync.ParseWays([]byte(yaml))
	if len(issues) != 0 {
		t.Fatalf("config issues: %v", issues)
	}
	return w.Orca
}

func TestProjectOrcaStatusSetsMappedStatus(t *testing.T) {
	f := &recordingOrca{}
	var out bytes.Buffer
	projectOrcaStatus(&out, f.query(true), projectCfg(t, "orca: {status: project}\n"), "in-review")
	if len(f.calls) != 1 {
		t.Fatalf("want one orca call, got %v", f.calls)
	}
	got := strings.Join(f.calls[0], " ")
	if got != "/bin/orca worktree set --worktree current --workspace-status in-review" {
		t.Fatalf("call = %q", got)
	}
}

func TestProjectOrcaStatusOffMakesNoCall(t *testing.T) {
	f := &recordingOrca{}
	var out bytes.Buffer
	projectOrcaStatus(&out, f.query(true), projectCfg(t, ""), "in-review")
	projectOrcaStatus(&out, f.query(true), projectCfg(t, "orca: {status: off}\n"), "in-review")
	if len(f.calls) != 0 || out.Len() != 0 {
		t.Fatalf("off must be silent and call nothing: calls=%v out=%q", f.calls, out.String())
	}
}

func TestProjectOrcaStatusUsesOverride(t *testing.T) {
	f := &recordingOrca{}
	var out bytes.Buffer
	cfg := projectCfg(t, "orca:\n  status: project\n  status_map:\n    blocked: todo\n")
	projectOrcaStatus(&out, f.query(true), cfg, "blocked")
	if len(f.calls) != 1 || f.calls[0][len(f.calls[0])-1] != "todo" {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestProjectOrcaStatusSkipsUnmappedStage(t *testing.T) {
	f := &recordingOrca{}
	var out bytes.Buffer
	projectOrcaStatus(&out, f.query(true), projectCfg(t, "orca: {status: project}\n"), "awaiting-legal")
	if len(f.calls) != 0 {
		t.Fatalf("a custom stage must not be projected: %v", f.calls)
	}
}

func TestProjectOrcaStatusNeverFails(t *testing.T) {
	cfg := projectCfg(t, "orca: {status: project}\n")
	// No Orca installed: one line, no call.
	f := &recordingOrca{}
	var out bytes.Buffer
	projectOrcaStatus(&out, f.query(false), cfg, "active")
	if len(f.calls) != 0 || strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "not projected") {
		t.Fatalf("missing Orca: calls=%v out=%q", f.calls, out.String())
	}
	// Orca refuses (not a workspace): one line, no panic, no error returned.
	f = &recordingOrca{err: errors.New("exit status 1")}
	out.Reset()
	projectOrcaStatus(&out, f.query(true), cfg, "active")
	if strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "not projected") {
		t.Fatalf("refused call: out=%q", out.String())
	}
}

func TestOrcaStatusConfigForRepoReadsFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, specsync.SpecSyncConfigPath), []byte("orca: {status: project}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !orcaStatusConfig(dir).Project() {
		t.Fatal("orca.status: project in the repo config should be read")
	}
	if orcaStatusConfig(t.TempDir()).Project() {
		t.Fatal("no config means off")
	}
}

func TestWorkspaceStageProjection(t *testing.T) {
	cfg := projectCfg(t, "orca: {status: project}\n")
	f := &recordingOrca{}
	var out bytes.Buffer
	projectWorkspaceStage(&out, f.query(true), cfg, "setup", "", "my-change")
	projectWorkspaceStage(&out, f.query(true), cfg, "archive", "", "my-change")
	projectWorkspaceStage(&out, f.query(true), cfg, "setup", "", "")
	if len(f.calls) != 2 {
		t.Fatalf("want 2 calls (no change means none), got %v", f.calls)
	}
	if f.calls[0][len(f.calls[0])-1] != "in-progress" || f.calls[1][len(f.calls[1])-1] != "in-progress" {
		t.Fatalf("setup→active and archive→auto both map to in-progress: %v", f.calls)
	}
}

// orcaScript writes a stand-in Orca CLI that logs its arguments and exits with
// the given status, and returns its path and the log's path.
func orcaScript(t *testing.T, exit int) (script, log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "calls.log")
	script = filepath.Join(dir, "orca")
	body := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %q\nexit %d\n", log, exit)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return script, log
}

func orcaCalls(t *testing.T, log string) string {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		return ""
	}
	return string(b)
}

func projectionRepo(t *testing.T, cfg string) (repo string, env []string) {
	t.Helper()
	repo, env = waysRepo(t, cfg)
	for _, name := range []string{"demo", "other"} {
		dir := filepath.Join(repo, "openspec", "changes", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "proposal.md"), []byte("# "+name+"\n\n## Why\nx\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	co := exec.Command("git", "checkout", "-q", "-b", "feat/demo")
	co.Dir = repo
	if out, err := co.CombinedOutput(); err != nil {
		t.Fatalf("git checkout: %v\n%s", err, out)
	}
	return repo, env
}

func TestSetStageProjectsOntoOrcaBoard(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := projectionRepo(t, "orca: {status: project}\n")
	script, log := orcaScript(t, 0)
	env = append(env, "ORCA_CLI_COMMAND="+script)

	if out, err := runIn(t, bin, repo, env, "set-stage", "demo", "in-review"); err != nil {
		t.Fatalf("set-stage: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(orcaCalls(t, log)); got != "worktree set --worktree current --workspace-status in-review" {
		t.Fatalf("orca calls = %q", got)
	}
	// A command that does not write a stage must leave a hand-moved card alone.
	if out, err := runIn(t, bin, repo, env, "changes"); err != nil {
		t.Fatalf("changes: %v\n%s", err, out)
	}
	if n := strings.Count(orcaCalls(t, log), "\n"); n != 1 {
		t.Fatalf("only the stage change may call Orca, got %d calls:\n%s", n, orcaCalls(t, log))
	}
}

func TestSetStageWithoutProjectionCallsNothing(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := projectionRepo(t, "board: acme/1\n")
	script, log := orcaScript(t, 0)
	env = append(env, "ORCA_CLI_COMMAND="+script)
	if out, err := runIn(t, bin, repo, env, "set-stage", "demo", "in-review"); err != nil {
		t.Fatalf("set-stage: %v\n%s", err, out)
	}
	if got := orcaCalls(t, log); got != "" {
		t.Fatalf("projection is opt-in, got a call: %q", got)
	}
}

func TestSetStageSurvivesAFailingOrca(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := projectionRepo(t, "orca: {status: project}\n")
	script, _ := orcaScript(t, 3)
	env = append(env, "ORCA_CLI_COMMAND="+script)
	out, err := runIn(t, bin, repo, env, "set-stage", "demo", "in-review")
	if err != nil {
		t.Fatalf("a refused Orca call must not fail set-stage: %v\n%s", err, out)
	}
	if !strings.Contains(out, "not projected") {
		t.Fatalf("want one line saying so:\n%s", out)
	}
	meta, rerr := os.ReadFile(filepath.Join(repo, "openspec", "changes", "demo", ".specsync", "metadata.json"))
	if rerr != nil || !strings.Contains(string(meta), "in-review") {
		t.Fatalf("the stage must still be written: %v %s", rerr, meta)
	}
}

func TestDoctorConfigNamesMisspelledStatusMapStage(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := waysRepo(t, "orca:\n  status: project\n  status_map:\n    actve: in-progress\n")
	out, err := runIn(t, bin, repo, env, "doctor", "config")
	if err == nil || !strings.Contains(out, "actve") {
		t.Fatalf("want a non-zero exit naming actve: err=%v\n%s", err, out)
	}
}

func TestSetStageOfAnotherChangeLeavesThisWorkspaceAlone(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := projectionRepo(t, "orca: {status: project}\n")
	script, log := orcaScript(t, 0)
	env = append(env, "ORCA_CLI_COMMAND="+script)
	if out, err := runIn(t, bin, repo, env, "set-stage", "other", "complete"); err != nil {
		t.Fatalf("set-stage: %v\n%s", err, out)
	}
	if got := orcaCalls(t, log); got != "" {
		t.Fatalf("this workspace is on demo; moving other must not move its card: %q", got)
	}
}

func TestSetStageAutoProjectsTheDerivedStage(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := projectionRepo(t, "orca: {status: project}\n")
	tasks := filepath.Join(repo, "openspec", "changes", "demo", "tasks.md")
	if err := os.WriteFile(tasks, []byte("- [x] 1. done\n- [x] 2. done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script, log := orcaScript(t, 0)
	env = append(env, "ORCA_CLI_COMMAND="+script)
	if out, err := runIn(t, bin, repo, env, "set-stage", "demo", "auto"); err != nil {
		t.Fatalf("set-stage: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(orcaCalls(t, log)); !strings.HasSuffix(got, "--workspace-status completed") {
		t.Fatalf("all tasks done means auto derives complete, got %q", got)
	}
}
