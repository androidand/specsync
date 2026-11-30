package specsync

import (
	"os"
	"path/filepath"
	"testing"
)

func writeUserConfig(t *testing.T, body string) {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if body == "" {
		return
	}
	dir := filepath.Join(xdg, "specsync")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeRepoConfig(t *testing.T, body string) string {
	t.Helper()
	repo := t.TempDir()
	if body == "" {
		return repo
	}
	if err := os.MkdirAll(filepath.Join(repo, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, SpecSyncConfigPath), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

const userWorktrees = `default-store: notes
worktrees:
  dir: ../worktrees
  path: "{dir}/{repo}/{name}"
  launcher: auto
  hooks: ["echo from-user-config"]
`

func TestUserWorktreeDefaultsApplyWithoutRepoSection(t *testing.T) {
	writeUserConfig(t, userWorktrees)
	for name, repoCfg := range map[string]string{
		"no repo config":                "",
		"repo config without worktrees": "flow: minimal\n",
	} {
		t.Run(name, func(t *testing.T) {
			w, issues := LoadWays(writeRepoConfig(t, repoCfg))
			if len(issues) > 0 {
				t.Fatalf("issues: %v", issues)
			}
			if w.Worktrees.Path != "{dir}/{repo}/{name}" || w.Worktrees.Dir != "../worktrees" || w.Worktrees.Launcher != "auto" {
				t.Fatalf("user default not applied: %+v", w.Worktrees)
			}
			if len(w.Worktrees.Hooks) != 0 {
				t.Fatalf("hooks must never come from the user config, got %v", w.Worktrees.Hooks)
			}
			if got := w.TrustedCommands(); len(got) != 0 {
				t.Fatalf("no commands to trust expected, got %v", got)
			}
		})
	}
}

func TestRepoWorktreeKeysWinOverUserDefaultsKeyByKey(t *testing.T) {
	writeUserConfig(t, userWorktrees)
	w, _ := LoadWays(writeRepoConfig(t, "worktrees:\n  dir: ../wt\n  hooks: [\"make setup\"]\n"))
	if w.Worktrees.Dir != "../wt" {
		t.Fatalf("the repo's dir must win, got %+v", w.Worktrees)
	}
	if w.Worktrees.Path != "{dir}/{repo}/{name}" || w.Worktrees.Launcher != "auto" {
		t.Fatalf("keys the repo leaves out must come from the user config, got %+v", w.Worktrees)
	}
	if len(w.Worktrees.Hooks) != 1 || w.Worktrees.Hooks[0] != "make setup" {
		t.Fatalf("repo hooks lost: %v", w.Worktrees.Hooks)
	}
}

func TestNoUserConfigKeepsBuiltInDefaults(t *testing.T) {
	writeUserConfig(t, "")
	w, _ := LoadWays(writeRepoConfig(t, ""))
	if w.Worktrees.Path != "" || w.Worktrees.Dir != "" || w.Worktrees.Launcher != "" {
		t.Fatalf("expected empty worktrees config, got %+v", w.Worktrees)
	}
	if DefaultStore() != "" {
		t.Fatalf("no default store expected")
	}
}

func TestUserConfigStillGivesDefaultStore(t *testing.T) {
	writeUserConfig(t, userWorktrees)
	t.Setenv(DefaultStoreEnv, "")
	if got := DefaultStore(); got != "notes" {
		t.Fatalf("default-store = %q, want notes", got)
	}
}

func TestUserDefaultPathResolvesAgainstEachRepo(t *testing.T) {
	writeUserConfig(t, userWorktrees)
	ws := t.TempDir()
	repo := filepath.Join(ws, "portal")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	w, _ := LoadWays(repo)
	p, ok := WorktreePath(w.Worktrees, repo, "4596", "page-header")
	want := filepath.Join(ws, "worktrees", "portal", "4596-page-header")
	if !ok || p != want {
		t.Fatalf("path = %q (%v), want %q", p, ok, want)
	}
}
