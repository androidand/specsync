package specsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeUserConfig points UserConfigEnv at a fresh file with body.
func writeUserConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(UserConfigEnv, p)
	return p
}

// userTestRepo makes a plain directory that stands for a repository, with an
// optional openspec/specsync.yml.
func userTestRepo(t *testing.T, parent, name, body string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(filepath.Join(dir, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if body != "" {
		if err := os.WriteFile(filepath.Join(dir, SpecSyncConfigPath), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestUserConfigAbsentChangesNothing(t *testing.T) {
	repo := userTestRepo(t, t.TempDir(), "r", "worktrees:\n  launcher: orca\n")
	w, issues := LoadWays(repo)
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	if w.Worktrees.Launcher != "orca" || w.UserConfig != "" || w.Sources["worktrees.launcher"] != SourceRepo {
		t.Fatalf("got %+v sources %v", w.Worktrees, w.Sources)
	}
}

func TestUserConfigAppliesToRepoWithoutConfig(t *testing.T) {
	writeUserConfig(t, "worktrees:\n  path: \"{dir}/{repo}/{name}\"\n  hooks: [echo hi]\n")
	repo := userTestRepo(t, t.TempDir(), "r", "")
	w, issues := LoadWays(repo)
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	if w.Worktrees.Path != "{dir}/{repo}/{name}" || !w.FromUser("worktrees.hooks") {
		t.Fatalf("got %+v sources %v", w.Worktrees, w.Sources)
	}
	if p, ok := WorktreePath(w.Worktrees, repo, "7", "fix-it"); !ok || p != filepath.Join(filepath.Dir(repo), "worktrees", "r", "7-fix-it") {
		t.Fatalf("path %q", p)
	}
}

func TestRepoWinsPerKeyAndListsReplace(t *testing.T) {
	writeUserConfig(t, "worktrees:\n  launcher: orca\n  path: \"{dir}/{repo}/{name}\"\nsave:\n  forbid_trailers: [A, B]\n")
	repo := userTestRepo(t, t.TempDir(), "r", "worktrees:\n  launcher: git\nsave:\n  forbid_trailers: [C]\n")
	w, issues := LoadWays(repo)
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	if w.Worktrees.Launcher != "git" || w.Worktrees.Path != "{dir}/{repo}/{name}" {
		t.Fatalf("worktrees %+v", w.Worktrees)
	}
	if strings.Join(w.Save.ForbidTrailers, ",") != "C" {
		t.Fatalf("a list must replace, got %v", w.Save.ForbidTrailers)
	}
	if w.Sources["worktrees.launcher"] != SourceRepo || w.Sources["worktrees.path"] != SourceUser {
		t.Fatalf("sources %v", w.Sources)
	}
}

func TestDeepestWorkspaceWins(t *testing.T) {
	ws := canonicalPath(t.TempDir())
	writeUserConfig(t, `worktrees:
  launcher: git
workspaces:
  - root: `+ws+`
    worktrees:
      launcher: auto
      branch: "{type}/{slug}"
  - root: `+filepath.Join(ws, "client")+`
    worktrees:
      launcher: orca
  - root: `+filepath.Join(ws, "elsewhere")+`
    worktrees:
      launcher: git
`)
	repo := userTestRepo(t, filepath.Join(ws, "client"), "r", "")
	w, issues := LoadWays(repo)
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	if w.Worktrees.Launcher != "orca" || w.Workspace != filepath.Join(ws, "client") {
		t.Fatalf("launcher %q workspace %q", w.Worktrees.Launcher, w.Workspace)
	}
	// Only the deepest entry applies; a shallower one is not merged in.
	if w.Worktrees.Branch != "" {
		t.Fatalf("branch from the shallower workspace leaked: %q", w.Worktrees.Branch)
	}
	if !strings.HasPrefix(w.Sources["worktrees.launcher"], SourceWorkspace) {
		t.Fatalf("sources %v", w.Sources)
	}
}

func TestWorkspaceRootThroughSymlinkAndHome(t *testing.T) {
	real := canonicalPath(t.TempDir())
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	t.Setenv("WS_ROOT", link)
	writeUserConfig(t, "workspaces:\n  - root: $WS_ROOT\n    worktrees:\n      dir: ~/wt\n")
	repo := userTestRepo(t, real, "r", "")
	w, issues := LoadWays(repo)
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	home, _ := os.UserHomeDir()
	if w.Worktrees.Dir != filepath.Join(home, "wt") {
		t.Fatalf("dir %q", w.Worktrees.Dir)
	}
}

func TestOutsideEveryWorkspaceUsesTopLevel(t *testing.T) {
	writeUserConfig(t, "worktrees:\n  launcher: auto\nworkspaces:\n  - root: /nowhere/at/all\n    worktrees:\n      launcher: orca\n")
	repo := userTestRepo(t, t.TempDir(), "r", "")
	w, _ := LoadWays(repo)
	if w.Worktrees.Launcher != "auto" || w.Workspace != "" {
		t.Fatalf("launcher %q workspace %q", w.Worktrees.Launcher, w.Workspace)
	}
}

func TestUserConfigIssuesNameTheFile(t *testing.T) {
	file := writeUserConfig(t, "gates:\n  - {name: t, run: go test}\nworkspace:\n  - root: /x\nworkspaces:\n  - worktrees:\n      launcher: git\n  - root: relative/dir\n  - root: /x\n    flow: strict\nworktrees:\n  launcher: sometimes\n")
	repo := userTestRepo(t, t.TempDir(), "r", "")
	_, issues := LoadWays(repo)
	want := []string{
		"gates is set per repository",
		`unknown key "workspace"`,
		"has no root",
		"must be absolute",
		"flow is set per repository",
		"launcher must be git or orca or auto",
	}
	all := ""
	for _, i := range issues {
		if i.File != file {
			t.Fatalf("issue without the file: %v", i)
		}
		all += i.String() + "\n"
	}
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("missing %q in:\n%s", w, all)
		}
	}
}

func TestDefaultStoreStillReadsTheUserConfig(t *testing.T) {
	writeUserConfig(t, "default-store: team\nworktrees:\n  launcher: git\n")
	t.Setenv(DefaultStoreEnv, "")
	if got := DefaultStore(); got != "team" {
		t.Fatalf("got %q", got)
	}
}

// User hooks run without trust; repo hooks are still refused. Without the
// source check in StartWork, the first case is refused too.
func TestStartTrustFollowsTheHookSource(t *testing.T) {
	t.Run("user hook runs", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "ran")
		writeUserConfig(t, "worktrees:\n  hooks: [\"touch "+marker+"\"]\n")
		clone := startRepo(t, "worktrees:\n  dir: ../wt\n")
		res, err := startIn(t, clone, StartOptions{})
		if err != nil {
			t.Fatalf("start: %v", err)
		}
		if res.Hooks != 1 {
			t.Fatalf("hooks run: %d", res.Hooks)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("hook did not run: %v", err)
		}
	})
	t.Run("repo hook refused", func(t *testing.T) {
		writeUserConfig(t, "worktrees:\n  launcher: git\n")
		clone := startRepo(t, "worktrees:\n  hooks: [\"true\"]\n")
		if _, err := startIn(t, clone, StartOptions{}); err == nil || !strings.Contains(err.Error(), "specsync trust") {
			t.Fatalf("want a trust refusal, got %v", err)
		}
	})
	t.Run("repo hook overrides user hook and needs trust", func(t *testing.T) {
		writeUserConfig(t, "worktrees:\n  hooks: [\"true\"]\n")
		clone := startRepo(t, "worktrees:\n  hooks: [\"false\"]\n")
		if _, err := startIn(t, clone, StartOptions{}); err == nil || !strings.Contains(err.Error(), "specsync trust") {
			t.Fatalf("want a trust refusal, got %v", err)
		}
	})
}
