package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	specsync "github.com/androidand/specsync"
)

func TestDoctorConfigNamesUserConfigWorkspaceAndSources(t *testing.T) {
	ws := t.TempDir()
	repo := filepath.Join(ws, "r")
	if err := os.MkdirAll(filepath.Join(repo, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, specsync.SpecSyncConfigPath), []byte("worktrees:\n  launcher: git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	body := "worktrees:\n  path: \"{dir}/{repo}/{name}\"\nworkspaces:\n  - root: " + ws + "\n    save:\n      forbid_trailers: [X]\n"
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(specsync.UserConfigEnv, cfg)

	d := configDiagnostic(repo)
	if d.UserConfig != cfg || d.Workspace != ws {
		t.Fatalf("user config %q workspace %q", d.UserConfig, d.Workspace)
	}
	if d.Sources["worktrees.path"] != specsync.SourceUser ||
		d.Sources["save.forbid_trailers"] != specsync.SourceWorkspace+ws ||
		d.Sources["worktrees.launcher"] != specsync.SourceRepo {
		t.Fatalf("sources %v", d.Sources)
	}
	if len(d.Issues) != 0 {
		t.Fatalf("issues %v", d.Issues)
	}
}

func TestDoctorConfigReportsUserConfigIssuesWithoutARepoFile(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("gates:\n  - {name: t, run: x}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(specsync.UserConfigEnv, cfg)
	d := configDiagnostic(t.TempDir())
	if len(d.Issues) != 1 || !strings.Contains(d.Issues[0].String(), cfg) {
		t.Fatalf("issues %v", d.Issues)
	}
}
