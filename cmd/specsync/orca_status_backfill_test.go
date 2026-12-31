package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const orcaListJSON = `{"ok":true,"result":{"worktrees":[
 {"id":"r1::/w/main","repoId":"r1","path":"/w/main","branch":"main","isMainWorktree":true,"workspaceStatus":"in-progress"},
 {"id":"r1::/w/a","repoId":"r1","path":"/w/a","branch":"feat/alpha","workspaceStatus":"in-progress"},
 {"id":"r1::/w/b","repoId":"r1","path":"/w/b","branch":"feat/beta"},
 {"id":"r1::/w/c","repoId":"r1","path":"/w/c","branch":"feat/gamma","workspaceStatus":"in-review"},
 {"id":"r1::/w/n","repoId":"r1","path":"/w/n","branch":"feat/nochange","workspaceStatus":"todo"},
 {"id":"r1::/w/z","repoId":"r1","path":"/w/z","branch":"feat/alpha-old","isArchived":true},
 {"id":"r2::/o/a","repoId":"r2","path":"/o/a","branch":"feat/alpha","workspaceStatus":"todo"}
]}}`

func TestParseOrcaWorktrees(t *testing.T) {
	ws, err := parseOrcaWorktrees([]byte(orcaListJSON))
	if err != nil || len(ws) != 7 {
		t.Fatalf("err=%v n=%d", err, len(ws))
	}
	if ws[2].WorkspaceStatus != "" || ws[1].WorkspaceStatus != "in-progress" {
		t.Fatalf("workspaceStatus read wrong: %+v", ws[1:3])
	}
	if _, err := parseOrcaWorktrees([]byte(`{"ok":false}`)); err == nil {
		t.Fatal("an unsuccessful Orca reply must be an error")
	}
}

func TestWorkspaceStatusPlan(t *testing.T) {
	ws, _ := parseOrcaWorktrees([]byte(orcaListJSON))
	stages := map[string]string{"feat/alpha": "in-review", "feat/beta": "active", "feat/gamma": "in-review"}
	rows := workspaceStatusPlan(ws, "r1", func(w orcaWorktree) (string, string) {
		if st, ok := stages[w.Branch]; ok {
			return strings.TrimPrefix(w.Branch, "feat/"), st
		}
		return "", ""
	}, projectCfg(t, "orca: {status: project}\n"))
	// main, no-change, archived and other-repo workspaces are left out.
	if len(rows) != 3 {
		t.Fatalf("want 3 rows, got %+v", rows)
	}
	want := map[string][2]string{"alpha": {"in-progress", "in-review"}, "beta": {"in-progress", "in-progress"}, "gamma": {"in-review", "in-review"}}
	for _, r := range rows {
		if w := want[r.Change]; r.Current != w[0] || r.Wanted != w[1] {
			t.Errorf("%s: current/wanted = %s/%s, want %v", r.Change, r.Current, r.Wanted, w)
		}
	}
	if !rows[0].Differs() || rows[1].Differs() || rows[2].Differs() {
		t.Fatalf("Differs wrong: %+v", rows)
	}
}

func TestPrintAndApplyWorkspaceStatus(t *testing.T) {
	rows := []statusRow{
		{ID: "r1::/w/a", Change: "alpha", Stage: "in-review", Current: "in-progress", Wanted: "in-review"},
		{ID: "r1::/w/c", Change: "gamma", Stage: "in-review", Current: "in-review", Wanted: "in-review"},
	}
	f := &recordingOrca{}
	var out bytes.Buffer
	_ = applyWorkspaceStatus(&out, f.query(true), rows, false)
	if len(f.calls) != 0 || !strings.Contains(out.String(), "alpha") || !strings.Contains(out.String(), "in-progress → in-review") {
		t.Fatalf("a dry run lists differences and writes nothing: calls=%v\n%s", f.calls, out.String())
	}
	out.Reset()
	_ = applyWorkspaceStatus(&out, f.query(true), rows, true)
	if len(f.calls) != 1 || strings.Join(f.calls[0][1:], " ") != "worktree set --worktree id:r1::/w/a --workspace-status in-review" {
		t.Fatalf("-apply sets only the workspaces that differ: %v", f.calls)
	}
}

func TestWorkspaceStatusCommandDryRunByDefault(t *testing.T) {
	bin := buildSpecsyncBinary(t)
	repo, env := projectionRepo(t, "orca: {status: project}\n")
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := filepath.Join(dir, "orca")
	body := "#!/bin/sh\necho \"$@\" >> '" + log + "'\ncase \"$1 $2\" in\n" +
		"  \"worktree current\") echo '{\"ok\":true,\"result\":{\"worktree\":{\"repoId\":\"r1\",\"path\":\"/x\"}}}' ;;\n" +
		"  \"worktree list\") echo '{\"ok\":true,\"result\":{\"worktrees\":[{\"id\":\"r1::/x\",\"repoId\":\"r1\",\"path\":\"" + repo + "\",\"branch\":\"feat/demo\",\"workspaceStatus\":\"completed\"}]}}' ;;\n" +
		"esac\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	env = append(env, "ORCA_CLI_COMMAND="+script)
	out, err := runIn(t, bin, repo, env, "workspace", "status", "-all")
	if err != nil {
		t.Fatalf("workspace status: %v\n%s", err, out)
	}
	if !strings.Contains(out, "demo") || !strings.Contains(out, "→") {
		t.Fatalf("the dry run should list the workspace that differs:\n%s", out)
	}
	b, _ := os.ReadFile(log)
	if strings.Contains(string(b), "worktree set") {
		t.Fatalf("without -apply nothing may be written:\n%s\n%s", out, b)
	}
}

func TestApplyWorkspaceStatusReportsFailures(t *testing.T) {
	rows := []statusRow{{ID: "r1::/w/a", Change: "alpha", Stage: "in-review", Current: "in-progress", Wanted: "in-review"}}
	f := &recordingOrca{err: errors.New("exit status 1")}
	var out bytes.Buffer
	failed := applyWorkspaceStatus(&out, f.query(true), rows, true)
	if failed != 1 || strings.Contains(out.String(), "set 1 workspace") {
		t.Fatalf("a refused set must be counted and not reported as done: failed=%d\n%s", failed, out.String())
	}
}

func TestWorkspaceStageIsReadFromTheWorkspacesOwnCheckout(t *testing.T) {
	here, sibling := t.TempDir(), t.TempDir()
	if got := workspaceOpenspec(sibling, here); got != here {
		t.Fatalf("a workspace without openspec/ falls back to this checkout: %q", got)
	}
	if err := os.MkdirAll(filepath.Join(sibling, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := workspaceOpenspec(sibling, here); got != filepath.Join(sibling, "openspec") {
		t.Fatalf("a sibling's own openspec/ wins, its stage may differ: %q", got)
	}
}

func TestWorkspaceStatusSaysWhenProjectionIsOff(t *testing.T) {
	f := &recordingOrca{out: `{"ok":true,"result":{"worktree":{"repoId":"r1","path":"/x"},"worktrees":[]}}`}
	var out bytes.Buffer
	if err := runWorkspaceStatus(&out, f.query(true), t.TempDir(), true, false, projectCfg(t, "")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "orca.status is off") {
		t.Fatalf("an off config must be said, not silent:\n%s", out.String())
	}
}
