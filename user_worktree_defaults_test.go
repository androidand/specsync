package specsync

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
			if got := w.RunnableCommands(); len(got) != 0 {
				t.Fatalf("no runnable commands expected from the user config, got %v", got)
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

func TestIssueSlugMatchesWhatPullDerives(t *testing.T) {
	for name, issue := range map[string]fakeIssue{
		"from the change marker": {Number: 7, URL: "https://github.com/o/r/issues/7", Title: "Add CSV export", State: "open",
			Body: "<!-- specsync:change=csv-export -->\n\n# Add CSV export\n"},
		"from the title": {Number: 8, URL: "https://github.com/o/r/issues/8", Title: "Fix the page header layout on the company overview page", State: "open",
			Body: "## Why\nIt breaks.\n"},
	} {
		t.Run(name, func(t *testing.T) {
			var calls [][]string
			prov := NewGitHubProviderFunc(ghRunner(issue, &calls))
			item, err := ReadIssue(context.Background(), prov, fmt.Sprint(issue.Number))
			if err != nil {
				t.Fatal(err)
			}
			slug, err := IssueSlug(item, "")
			if err != nil {
				t.Fatal(err)
			}
			res, err := Pull(context.Background(), PullOptions{OpenSpecDir: t.TempDir(), Provider: prov, IssueID: fmt.Sprint(issue.Number), DryRun: true})
			if err != nil {
				t.Fatal(err)
			}
			if slug != res.Slug || len(slug) > maxSlugLen {
				t.Fatalf("IssueSlug = %q, Pull derives %q", slug, res.Slug)
			}
		})
	}
}

func TestWorktreePlanNamesTheFolderAfterTheChange(t *testing.T) {
	writeUserConfig(t, userWorktrees)
	ws := t.TempDir()
	repo := filepath.Join(ws, "portal")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	w, _ := LoadWays(repo)
	p, branch := WorktreePlan(w.Worktrees, repo, "", "4656", "organisation-info")
	if p != filepath.Join(ws, "worktrees", "portal", "4656-organisation-info") || branch != "feat/4656-organisation-info" {
		t.Fatalf("got %s on %s", p, branch)
	}
}

func TestInvalidUserWorktreesAreReportedNotApplied(t *testing.T) {
	writeUserConfig(t, "worktrees:\n  path: \"{dir}/{repo}/{bogus}\"\n  colour: blue\n")
	w, issues := LoadWays(writeRepoConfig(t, ""))
	if len(issues) < 2 {
		t.Fatalf("want the bad placeholder and the unknown key reported, got %v", issues)
	}
	for _, i := range issues {
		if !strings.Contains(i.Msg, "config.yaml") {
			t.Fatalf("issue does not name the user config: %v", i)
		}
	}
	if w.Worktrees.Path != "" {
		t.Fatalf("an invalid user section must not apply, got %+v", w.Worktrees)
	}
}

func TestIssueSlugRefusesSlicesAndUnsafeMarkers(t *testing.T) {
	for name, body := range map[string]string{
		"slice":       "<!-- specsync:change=big:slice-2 -->\n",
		"path escape": "<!-- specsync:change=../../tmp/x -->\n",
	} {
		t.Run(name, func(t *testing.T) {
			issue := fakeIssue{Number: 9, URL: "https://github.com/o/r/issues/9", Title: "Something", State: "open", Body: body}
			var calls [][]string
			item, err := ReadIssue(context.Background(), NewGitHubProviderFunc(ghRunner(issue, &calls)), "9")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := IssueSlug(item, ""); err == nil {
				t.Fatal("want an error before any worktree is made")
			}
		})
	}
}
