package specsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTargetsBlockAndInline(t *testing.T) {
	block := "targets:\n  - github:acme/backend\n  - github:acme/frontend\n"
	got := parseTargets(block)
	if len(got) != 2 || got[0] != "github:acme/backend" || got[1] != "github:acme/frontend" {
		t.Fatalf("block form: got %v", got)
	}
	inline := parseTargets(`targets: [github:acme/backend, "github:acme/frontend"]`)
	if len(inline) != 2 || inline[1] != "github:acme/frontend" {
		t.Fatalf("inline form: got %v", inline)
	}
	if got := parseTargets("board: acme/6\n"); len(got) != 0 {
		t.Fatalf("no targets key should yield none, got %v", got)
	}
}

func TestWriteChangeTargetsPreservesOtherKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ChangeConfigPath)
	if err := os.WriteFile(path, []byte("board: acme/6\ntargets:\n  - github:acme/old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteChangeTargets(dir, []string{"github:acme/new"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "board: acme/6\ntargets:\n  - github:acme/new\n" {
		t.Fatalf("unexpected rewrite:\n%q", got)
	}
	if got := ChangeTargets(dir); len(got) != 1 || got[0] != "github:acme/new" {
		t.Fatalf("round-trip: got %v", got)
	}
}

func TestGitHubTargetReposSkipsOtherProviders(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ChangeConfigPath),
		[]byte("targets:\n  - github:acme/backend\n  - beads\n  - mcp:linear\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := GitHubTargetRepos(dir)
	if len(got) != 1 || got[0] != "acme/backend" {
		t.Fatalf("got %v", got)
	}
}

func TestResolveSpecRootPrefersFlagOverDeclaredStore(t *testing.T) {
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "openspec", "config.yaml"), []byte("store: some-store\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	explicit := filepath.Join(cwd, "elsewhere")
	root, err := ResolveSpecRoot(explicit, true, "", cwd)
	if err != nil {
		t.Fatal(err)
	}
	if root.Rule != RootRuleFlag || root.Dir != explicit {
		t.Fatalf("got %+v", root)
	}
}

func TestResolveSpecRootFallsBackToRepoLocal(t *testing.T) {
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, "openspec", "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := ResolveSpecRoot("openspec", false, "", cwd)
	if err != nil {
		t.Fatal(err)
	}
	if root.Rule != RootRuleLocal || root.IsStore() {
		t.Fatalf("got %+v", root)
	}
}

func TestResolvedRootValidateReportsMissingChanges(t *testing.T) {
	dir := t.TempDir()
	if err := ResolveRootFor(dir).Validate(); err == nil {
		t.Fatal("expected an error for a root with no changes/ directory")
	}
}

// ResolveRootFor is a test helper mirroring a repo-local resolution.
func ResolveRootFor(dir string) ResolvedRoot {
	return ResolvedRoot{Dir: dir, Rule: RootRuleLocal}
}

func TestStoreIDAtDetectsMarker(t *testing.T) {
	storeRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storeRoot, ".openspec-store"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storeRoot, StoreMarkerPath), []byte("version: 1\nid: team-plans\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := storeIDAt(filepath.Join(storeRoot, "openspec")); got != "team-plans" {
		t.Fatalf("got %q", got)
	}
	if got := storeIDAt(filepath.Join(t.TempDir(), "openspec")); got != "" {
		t.Fatalf("non-store should yield empty, got %q", got)
	}
}

func TestParseStoreListEnvelopes(t *testing.T) {
	wrapped := []byte(`{"stores":[{"id":"a","root":"/tmp/a"}]}`)
	got, err := parseStoreList(wrapped)
	if err != nil || len(got) != 1 || got[0].location() != "/tmp/a" {
		t.Fatalf("wrapped: %v %v", got, err)
	}
	bare := []byte(`[{"id":"b","location":"/tmp/b"}]`)
	got, err = parseStoreList(bare)
	if err != nil || len(got) != 1 || got[0].location() != "/tmp/b" {
		t.Fatalf("bare: %v %v", got, err)
	}
}

// fakeOpenspecStores puts an `openspec` shim on PATH whose `store list --json`
// reports the given id at the given location, and isolates the user config.
func fakeOpenspecStores(t *testing.T, id, loc string) (home string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\necho '[{\"id\":\"" + id + "\",\"root\":\"" + loc + "\"}]'\n"
	if err := os.WriteFile(filepath.Join(bin, "openspec"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(DefaultStoreEnv, "")
	return home
}

func TestDefaultStoreFromEnvAndConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv(DefaultStoreEnv, "")
	t.Setenv(UserConfigEnv, "")
	if got := DefaultStore(); got != "" {
		t.Fatalf("nothing configured, got %q", got)
	}
	cfg := filepath.Join(home, UserConfigPath)
	if err := os.MkdirAll(filepath.Dir(cfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("default-store: from-file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DefaultStore(); got != "from-file" {
		t.Fatalf("config file: got %q", got)
	}
	t.Setenv(DefaultStoreEnv, "from-env")
	if got := DefaultStore(); got != "from-env" {
		t.Fatalf("env should beat the file: got %q", got)
	}
}

func TestResolveSpecRootUsesDefaultStoreWhenNoLocalOpenspec(t *testing.T) {
	storeRoot := t.TempDir()
	fakeOpenspecStores(t, "team", storeRoot)
	t.Setenv(DefaultStoreEnv, "team")
	root, err := ResolveSpecRoot("openspec", false, "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if root.Rule != RootRuleDefault || root.StoreID != "team" || root.Dir != filepath.Join(storeRoot, "openspec") {
		t.Fatalf("got %+v", root)
	}
}

func TestResolveSpecRootLocalOpenspecBeatsDefaultStore(t *testing.T) {
	fakeOpenspecStores(t, "team", t.TempDir())
	t.Setenv(DefaultStoreEnv, "team")
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, "openspec", "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := ResolveSpecRoot("openspec", false, "", cwd)
	if err != nil {
		t.Fatal(err)
	}
	if root.Rule != RootRuleLocal {
		t.Fatalf("local openspec must win, got %+v", root)
	}
}

func TestResolveSpecRootFlagsAndDeclaredStoreBeatDefaultStore(t *testing.T) {
	storeRoot := t.TempDir()
	fakeOpenspecStores(t, "team", storeRoot)
	t.Setenv(DefaultStoreEnv, "team")
	cwd := t.TempDir()

	root, err := ResolveSpecRoot(filepath.Join(cwd, "x"), true, "", cwd)
	if err != nil || root.Rule != RootRuleFlag {
		t.Fatalf("-openspec: %+v %v", root, err)
	}
	root, err = ResolveSpecRoot("openspec", false, "team", cwd)
	if err != nil || root.Rule != RootRuleStore {
		t.Fatalf("-store: %+v %v", root, err)
	}
	if err := os.MkdirAll(filepath.Join(cwd, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "openspec", "config.yaml"), []byte("store: team\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err = ResolveSpecRoot("openspec", false, "", cwd)
	if err != nil || root.Rule != RootRuleDeclare {
		t.Fatalf("config store: %+v %v", root, err)
	}
}

func TestResolveSpecRootWithoutDefaultKeepsMissingLocalError(t *testing.T) {
	fakeOpenspecStores(t, "team", t.TempDir())
	cwd := t.TempDir()
	t.Chdir(cwd)
	root, err := ResolveSpecRoot("openspec", false, "", cwd)
	if err != nil || root.Rule != RootRuleLocal {
		t.Fatalf("got %+v %v", root, err)
	}
	err = root.Validate()
	if err == nil {
		t.Fatal("want an error for a missing openspec/")
	}
	for _, want := range []string{"specsync init", "-store <id>", "normal"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error should name %q, got:\n%v", want, err)
		}
	}
}

func TestDefaultStoreIgnoresInlineCommentAndHonorsXDG(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(DefaultStoreEnv, "")
	t.Setenv(UserConfigEnv, "")
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	cfg := filepath.Join(xdg, "specsync", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("default-store: team  # shared specs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DefaultStore(); got != "team" {
		t.Fatalf("got %q, want team", got)
	}
}

func TestResolveSpecRootFromSubdirectoryDoesNotUseDefaultStore(t *testing.T) {
	fakeOpenspecStores(t, "team", t.TempDir())
	t.Setenv(DefaultStoreEnv, "team")
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "openspec", "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(repo, "pkg", "x")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := ResolveSpecRoot("openspec", false, "", sub)
	if err != nil {
		t.Fatal(err)
	}
	if root.Rule != RootRuleLocal {
		t.Fatalf("a parent openspec/ must keep the default store out, got %+v", root)
	}
}

func TestResolveSpecRootFromALinkedWorktreeUsesTheMainCheckout(t *testing.T) {
	fakeOpenspecStores(t, "team", t.TempDir())
	t.Setenv(DefaultStoreEnv, "team")
	base, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(base, "repo")
	gitFixture(t, base, "init", "-q", "-b", "main", repo)
	commitFile(t, repo, "README.md", "x\n")
	if err := os.MkdirAll(filepath.Join(repo, "openspec", "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(base, "wt")
	gitFixture(t, repo, "worktree", "add", "-q", "-b", "feat/x", wt)
	sub := filepath.Join(wt, "pkg")
	os.MkdirAll(sub, 0o755)
	for _, cwd := range []string{wt, sub} {
		root, err := ResolveSpecRoot("openspec", false, "", cwd)
		if err != nil {
			t.Fatal(err)
		}
		if root.Rule != RootRuleMain || root.Dir != filepath.Join(repo, "openspec") {
			t.Fatalf("%s: want the main checkout's openspec/, got %+v", cwd, root)
		}
	}
	if err := os.MkdirAll(filepath.Join(wt, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if root, _ := ResolveSpecRoot("openspec", false, "", wt); root.Rule != RootRuleLocal {
		t.Fatalf("a worktree's own openspec/ wins, got %+v", root)
	}
}

func TestTheMainCheckoutRuleIgnoresAnOpenspecAboveTheRepository(t *testing.T) {
	t.Setenv(DefaultStoreEnv, "")
	base, _ := filepath.EvalSymlinks(t.TempDir())
	os.MkdirAll(filepath.Join(base, "openspec"), 0o755) // an unrelated folder above the repository
	repo := filepath.Join(base, "repo")
	gitFixture(t, base, "init", "-q", "-b", "main", repo)
	commitFile(t, repo, "README.md", "x\n")
	if OpenspecInRepo(repo) {
		t.Fatal("an openspec/ above the repository is not the repository's")
	}
	os.MkdirAll(filepath.Join(repo, "openspec", "changes"), 0o755)
	wt := filepath.Join(base, "wt")
	gitFixture(t, repo, "worktree", "add", "-q", "-b", "feat/x", wt)
	root, err := ResolveSpecRoot("openspec", false, "", wt)
	if err != nil || root.Rule != RootRuleMain || root.Dir != filepath.Join(repo, "openspec") {
		t.Fatalf("want the main checkout's openspec/, got %+v %v", root, err)
	}
}

func TestTheMainCheckoutRuleRefusesATrackedOpenspec(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(base, "repo")
	gitFixture(t, base, "init", "-q", "-b", "main", repo)
	commitFile(t, repo, "README.md", "x\n")
	gitFixture(t, repo, "branch", "old")
	os.MkdirAll(filepath.Join(repo, "openspec"), 0o755)
	commitFile(t, repo, filepath.Join("openspec", "project.md"), "x\n")
	wt := filepath.Join(base, "wt")
	gitFixture(t, repo, "worktree", "add", "-q", wt, "old")
	if _, err := ResolveSpecRoot("openspec", false, "", wt); err == nil || !strings.Contains(err.Error(), "merge or rebase") {
		t.Fatalf("a branch merely missing the tracked openspec/ must not write into the main checkout: %v", err)
	}
	if root, err := ResolveSpecRoot(filepath.Join(repo, "openspec"), true, "", wt); err != nil || root.Rule != RootRuleFlag {
		t.Fatalf("-openspec is the way out: %+v %v", root, err)
	}
}

// An openspec/ in a folder above the repository (a workspace's own planning)
// does not turn the default store off for the repositories below it.
func TestResolveSpecRootUsesDefaultStoreBelowAnUnrelatedOpenspec(t *testing.T) {
	storeRoot := t.TempDir()
	fakeOpenspecStores(t, "team", storeRoot)
	t.Setenv(DefaultStoreEnv, "team")
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "openspec", "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(workspace, "app")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "init", "-q")
	root, err := ResolveSpecRoot("openspec", false, "", repo)
	if err != nil {
		t.Fatal(err)
	}
	if root.Rule != RootRuleDefault || root.StoreID != "team" {
		t.Fatalf("an openspec/ above the repository must not hide the default store, got %+v", root)
	}
}

// A repository subfolder whose repository top holds openspec/ keeps the default store out.
func TestResolveSpecRootFromARepoSubfolderWithOpenspecAtTheTop(t *testing.T) {
	fakeOpenspecStores(t, "team", t.TempDir())
	t.Setenv(DefaultStoreEnv, "team")
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	if err := os.MkdirAll(filepath.Join(repo, "openspec", "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(repo, "pkg", "x")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := ResolveSpecRoot("openspec", false, "", sub)
	if err != nil {
		t.Fatal(err)
	}
	if root.Rule == RootRuleDefault {
		t.Fatalf("the repository's own openspec/ must keep the default store out, got %+v", root)
	}
}
