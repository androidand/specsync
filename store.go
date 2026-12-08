package specsync

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ChangeConfigPath is the committed per-change config, relative to a change
// folder. It is deliberately NOT under .specsync/, which is gitignored: a
// change's targets must travel with the change to every teammate's clone.
const ChangeConfigPath = "specsync.yml"

// StoreMarkerPath identifies a standalone OpenSpec store, relative to the
// store root (the parent of its openspec/ directory).
const StoreMarkerPath = ".openspec-store/store.yaml"

// RootRule names which branch of the spec-root resolution order was taken.
type RootRule string

const (
	RootRuleFlag    RootRule = "flag"          // -openspec
	RootRuleStore   RootRule = "store-flag"    // -store
	RootRuleDeclare RootRule = "config-store"  // openspec/config.yaml store:
	RootRuleLocal   RootRule = "repo-local"    // ./openspec
	RootRuleDefault RootRule = "default-store" // user-level default store
	RootRuleMain    RootRule = "main-checkout" // a linked worktree without openspec/ uses the main checkout's
)

// DefaultStoreEnv names the environment variable that selects a default store.
const DefaultStoreEnv = "SPECSYNC_DEFAULT_STORE"

// UserConfigPath is the user-level config file, relative to the home directory.
const UserConfigPath = ".config/specsync/config.yaml"

// DefaultStore returns the user's default store id: $SPECSYNC_DEFAULT_STORE,
// else `default-store:` in ~/.config/specsync/config.yaml, else "".
func DefaultStore() string {
	if v := strings.TrimSpace(os.Getenv(DefaultStoreEnv)); v != "" {
		return v
	}
	path := userConfigFile()
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	v := scalarField(string(data), "default-store")
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// userConfigFile is the user config's path: $XDG_CONFIG_HOME/specsync/config.yaml,
// else ~/.config/specsync/config.yaml, else "" when there is no home directory.
func userConfigFile() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "specsync", "config.yaml")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, UserConfigPath)
	}
	return ""
}

// ResolvedRoot is a spec root and how it was found.
type ResolvedRoot struct {
	Dir     string // absolute path to the openspec/ directory
	Rule    RootRule
	StoreID string // non-empty when the root is a store
}

// IsStore reports whether the root lives in a standalone store repo.
func (r ResolvedRoot) IsStore() bool { return r.StoreID != "" }

// ResolveSpecRoot locates the openspec/ directory to operate on.
// Order: -openspec flag → -store id → config.yaml store: → ./openspec → the main
// checkout's openspec/ (from a linked worktree without one) → default store.
// The default store applies only when the repository has no openspec/ (an
// openspec/ in a folder above the repository does not count), so a repo that
// keeps its own specs always wins.
//
// flagSet distinguishes "-openspec was passed" from "-openspec defaulted",
// because the default value is itself a valid relative path.
func ResolveSpecRoot(flagPath string, flagSet bool, storeID, cwd string) (ResolvedRoot, error) {
	if flagSet && flagPath != "" {
		abs, err := filepath.Abs(flagPath)
		if err != nil {
			return ResolvedRoot{}, err
		}
		return ResolvedRoot{Dir: abs, Rule: RootRuleFlag, StoreID: storeIDAt(abs)}, nil
	}
	if storeID != "" {
		dir, err := StoreLocation(storeID)
		if err != nil {
			return ResolvedRoot{}, err
		}
		return ResolvedRoot{Dir: filepath.Join(dir, "openspec"), Rule: RootRuleStore, StoreID: storeID}, nil
	}
	local := filepath.Join(cwd, "openspec")
	main, err := MainCheckoutOpenspec(cwd)
	if err != nil {
		return ResolvedRoot{}, err
	}
	if main != "" {
		local = main
	}
	if declared := ReadDeclaredStore(local); declared != "" {
		dir, err := StoreLocation(declared)
		if err != nil {
			return ResolvedRoot{}, fmt.Errorf("%s declares store %q: %w", filepath.Join(local, "config.yaml"), declared, err)
		}
		return ResolvedRoot{Dir: filepath.Join(dir, "openspec"), Rule: RootRuleDeclare, StoreID: declared}, nil
	}
	abs, err := filepath.Abs(flagPath)
	if err != nil {
		return ResolvedRoot{}, err
	}
	if main != "" {
		return ResolvedRoot{Dir: main, Rule: RootRuleMain, StoreID: storeIDAt(main)}, nil
	}
	if !OpenspecInRepo(cwd) {
		if def := DefaultStore(); def != "" {
			dir, err := StoreLocation(def)
			if err != nil {
				return ResolvedRoot{}, fmt.Errorf("default store %q: %w", def, err)
			}
			return ResolvedRoot{Dir: filepath.Join(dir, "openspec"), Rule: RootRuleDefault, StoreID: def}, nil
		}
	}
	return ResolvedRoot{Dir: abs, Rule: RootRuleLocal, StoreID: storeIDAt(abs)}, nil
}

// Validate reports an actionable error when the resolved root holds no
// changes directory, rather than letting callers print an empty result.
func (r ResolvedRoot) Validate() error {
	if info, err := os.Stat(r.Dir); err != nil || !info.IsDir() {
		if r.IsStore() {
			return fmt.Errorf("store %q has no openspec/ directory at %s", r.StoreID, r.Dir)
		}
		return fmt.Errorf("no openspec/ directory at %s.\n"+
			"A repo with no specs is normal; nothing is created unless you ask.\n"+
			"For a scratch spec in this worktree (kept out of git): specsync init\n"+
			"For a shared store: -store <id>, or set a default store (%s or default-store: in ~/%s)",
			r.Dir, DefaultStoreEnv, UserConfigPath)
	}
	changes := filepath.Join(r.Dir, "changes")
	if info, err := os.Stat(changes); err != nil || !info.IsDir() {
		return fmt.Errorf("no changes/ directory at %s", changes)
	}
	return nil
}

// storeIDAt returns the store id when the given openspec/ dir sits inside a
// store repo, or "" when it does not.
func storeIDAt(openspecDir string) string {
	marker := filepath.Join(filepath.Dir(openspecDir), StoreMarkerPath)
	data, err := os.ReadFile(marker)
	if err != nil {
		return ""
	}
	if id := scalarField(string(data), "id"); id != "" {
		return id
	}
	return filepath.Base(filepath.Dir(openspecDir))
}

// ReadDeclaredStore returns the `store:` id declared in <openspecDir>/config.yaml,
// or "" when the file is absent or declares none.
func ReadDeclaredStore(openspecDir string) string {
	data, err := os.ReadFile(filepath.Join(openspecDir, "config.yaml"))
	if err != nil {
		return ""
	}
	return scalarField(string(data), "store")
}

// storeListEntry tolerates the several names OpenSpec has used for a store's
// local path while stores are beta.
type storeListEntry struct {
	ID       string `json:"id"`
	Root     string `json:"root"`
	Location string `json:"location"`
	Path     string `json:"path"`
}

func (e storeListEntry) location() string {
	for _, v := range []string{e.Root, e.Location, e.Path} {
		if v != "" {
			return v
		}
	}
	return ""
}

// StoreLocation resolves a store id to its local path using OpenSpec's own
// machine registry. specsync keeps no second registry; the format stays
// OpenSpec's to change.
func StoreLocation(id string) (string, error) {
	out, err := exec.Command("openspec", "store", "list", "--json").Output()
	if err != nil {
		return "", fmt.Errorf("openspec store list --json (is openspec installed?): %w", err)
	}
	entries, err := parseStoreList(out)
	if err != nil {
		return "", err
	}
	var known []string
	for _, e := range entries {
		loc := e.location()
		if e.ID == id {
			if loc == "" {
				return "", fmt.Errorf("store %q is registered without a location", id)
			}
			return loc, nil
		}
		known = append(known, e.ID)
	}
	if len(known) == 0 {
		return "", fmt.Errorf("store %q is not registered; run: openspec store register <path>", id)
	}
	return "", fmt.Errorf("store %q is not registered (known: %s); run: openspec store register <path>", id, strings.Join(known, ", "))
}

// parseStoreList accepts either a bare array or an object wrapping one, since
// stores are beta and the envelope has moved between releases.
func parseStoreList(data []byte) ([]storeListEntry, error) {
	var direct []storeListEntry
	if err := json.Unmarshal(data, &direct); err == nil {
		return direct, nil
	}
	var wrapped struct {
		Stores []storeListEntry `json:"stores"`
		Items  []storeListEntry `json:"items"`
	}
	if err := json.Unmarshal(data, &wrapped); err != nil {
		return nil, fmt.Errorf("parse openspec store list output: %w", err)
	}
	if len(wrapped.Stores) > 0 {
		return wrapped.Stores, nil
	}
	return wrapped.Items, nil
}

// ChangeTargets returns the provider keys a change declares in its committed
// specsync.yml, or nil when it declares none.
func ChangeTargets(changeDir string) []string {
	data, err := os.ReadFile(filepath.Join(changeDir, ChangeConfigPath))
	if err != nil {
		return nil
	}
	return parseTargets(string(data))
}

// WriteChangeTargets records a change's target provider keys, preserving any
// other keys already in the file.
func WriteChangeTargets(changeDir string, targets []string) error {
	if len(targets) == 0 {
		return nil
	}
	path := filepath.Join(changeDir, ChangeConfigPath)
	var kept []string
	if data, err := os.ReadFile(path); err == nil {
		inTargets := false
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "targets:") {
				inTargets = true
				continue
			}
			if inTargets {
				if strings.HasPrefix(trimmed, "-") || trimmed == "" {
					continue
				}
				inTargets = false
			}
			if trimmed != "" {
				kept = append(kept, line)
			}
		}
	}
	var b strings.Builder
	for _, line := range kept {
		b.WriteString(line + "\n")
	}
	b.WriteString("targets:\n")
	for _, t := range targets {
		b.WriteString("  - " + t + "\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// ChangeKind returns the kind a change's committed specsync.yml declares
// (`kind: bug`, written by spinoff -kind), or "" for none. A trailing comment
// is ignored. An unknown kind, or epic (a change's own issue is never an
// epic), reads as none with an error saying so.
func ChangeKind(changeDir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(changeDir, ChangeConfigPath))
	if err != nil {
		return "", nil
	}
	for _, line := range strings.Split(string(data), "\n") {
		v, ok := strings.CutPrefix(line, "kind:")
		if !ok {
			continue
		}
		if i := strings.Index(v, " #"); i >= 0 {
			v = v[:i]
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		kind, err := ParseKind(v)
		if err == nil && kind == KindEpic {
			err = fmt.Errorf("kind epic is for epics, not a change's own issue")
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w; use bug, task or followup", ChangeConfigPath, err)
		}
		return kind, nil
	}
	return "", nil
}

// WriteChangeKind records a change's kind, preserving the file's other keys.
func WriteChangeKind(changeDir, kind string) error {
	if kind == "" {
		return nil
	}
	path := filepath.Join(changeDir, ChangeConfigPath)
	var b strings.Builder
	if data, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
			if line != "" && !strings.HasPrefix(line, "kind:") {
				b.WriteString(line + "\n")
			}
		}
	}
	b.WriteString("kind: " + kind + "\n")
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// RepoFromProviderKey extracts "owner/name" from a "github:owner/name" key.
// Keys for other providers, and bare keys, yield "".
func RepoFromProviderKey(key string) string {
	rest, ok := strings.CutPrefix(key, "github:")
	if !ok || rest == "" {
		return ""
	}
	return rest
}

// GitHubTargetRepos returns the GitHub repos a change targets, in order.
func GitHubTargetRepos(changeDir string) []string {
	var out []string
	for _, t := range ChangeTargets(changeDir) {
		if repo := RepoFromProviderKey(t); repo != "" {
			out = append(out, repo)
		}
	}
	return out
}

func parseTargets(src string) []string {
	var out []string
	inTargets := false
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "targets:") {
			inTargets = true
			if v := strings.TrimSpace(strings.TrimPrefix(trimmed, "targets:")); v != "" && v != "[]" {
				for _, part := range strings.Split(strings.Trim(v, "[]"), ",") {
					if p := strings.Trim(strings.TrimSpace(part), `"'`); p != "" {
						out = append(out, p)
					}
				}
				inTargets = false
			}
			continue
		}
		if !inTargets {
			continue
		}
		if !strings.HasPrefix(trimmed, "-") {
			break
		}
		if v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "-")), `"'`); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// scalarField reads a top-level "key: value" scalar from minimal YAML.
func scalarField(src, key string) string {
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		return strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return ""
}

// MainCheckoutOpenspec returns the main checkout's openspec/ when dir is in a
// linked worktree that has none of its own, else "". A scratch openspec/ (one
// git does not track) lives only in the main checkout, so this is how verbs run
// inside a worktree made by start find its change; nothing is copied or moved.
// When the main checkout tracks its openspec/, the worktree's branch is merely
// missing it, and writing into the main checkout would be wrong: that is an
// error naming the way out.
func MainCheckoutOpenspec(dir string) (string, error) {
	top := repoTop(dir)
	if top == "" || OpenspecInRepo(dir) {
		return "", nil
	}
	main := mainCheckout(dir)
	if resolved(main) == resolved(top) {
		return "", nil
	}
	spec := filepath.Join(main, "openspec")
	if info, err := os.Stat(spec); err != nil || !info.IsDir() {
		return "", nil
	}
	if tracked, _ := gitIn(context.Background(), main, "ls-files", "--", "openspec"); tracked != "" {
		return "", fmt.Errorf("this worktree has no openspec/, but the main checkout (%s) tracks one: bring the default branch into this branch (merge or rebase it), or pass -openspec <dir>", main)
	}
	return spec, nil
}

// OpenspecInRepo reports whether dir or a parent up to the top of its git
// repository holds openspec/, so an unrelated openspec/ in a folder above the
// repository does not count. Outside git it is openspecAbove.
func OpenspecInRepo(dir string) bool {
	top := repoTop(dir)
	if top == "" {
		return openspecAbove(dir)
	}
	top = resolved(top)
	for d := dir; ; d = filepath.Dir(d) {
		if info, err := os.Stat(filepath.Join(d, "openspec")); err == nil && info.IsDir() {
			return true
		}
		if resolved(d) == top || filepath.Dir(d) == d {
			return false
		}
	}
}

// repoTop is the top of dir's git working tree, or "" outside git.
func repoTop(dir string) string {
	top, err := gitIn(context.Background(), dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return top
}

// openspecAbove reports whether dir or any parent holds an openspec/ directory,
// so running from a subdirectory of a repo with specs never falls back to the
// default store.
func openspecAbove(dir string) bool {
	for {
		if info, err := os.Stat(filepath.Join(dir, "openspec")); err == nil && info.IsDir() {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}
