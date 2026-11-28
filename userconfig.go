package specsync

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// UserConfigEnv overrides where the user config is read from (used by tests,
// and by anyone who keeps it elsewhere).
const UserConfigEnv = "SPECSYNC_USER_CONFIG"

// Layer names recorded in Ways.Sources.
const (
	SourceRepo      = "repo"
	SourceUser      = "user"
	SourceWorkspace = "workspace "
)

// layeredSections are the sections the user config may set for every repo, or
// per workspace. Everything else describes one repository and stays in its file.
var layeredSections = []string{"worktrees", "save", "pr", "cleanup", "sync"}

// repoOnlyKeys are refused in the user config, with a reason.
var repoOnlyKeys = []string{"gates", "flow", "board", "text", "ideas_repo"}

// userTopKeys are the top-level keys the user config accepts.
var userTopKeys = append(append([]string{}, layeredSections...), "workspaces", "default-store")

// UserConfigFile is the user config: $SPECSYNC_USER_CONFIG, else
// $XDG_CONFIG_HOME/specsync/config.yaml, else ~/.config/specsync/config.yaml.
// It is "" when no home directory is known.
func UserConfigFile() string {
	if p := os.Getenv(UserConfigEnv); p != "" {
		return p
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "specsync", "config.yaml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, UserConfigPath)
}

// expandHome expands a leading ~/ and any $VAR or ${VAR} in a configured path,
// so one config works on any machine. Placeholders such as {dir} are untouched.
func expandHome(p string) string {
	if p == "" {
		return p
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return os.ExpandEnv(p)
}

type configLayer struct {
	source string
	node   *YNode // a map holding only layered sections
}

type userLayers struct {
	file      string
	workspace string
	layers    []configLayer // lowest first: user, then the matching workspace
}

// loadUserLayers reads the user config and returns its top-level layer and the
// workspace layer that applies to repoRoot, with every problem found in it.
func loadUserLayers(repoRoot string) (userLayers, []ConfigIssue) {
	file := UserConfigFile()
	if file == "" {
		return userLayers{}, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return userLayers{}, nil
	}
	out := userLayers{file: file}
	var issues []ConfigIssue
	add := func(line int, key, format string, a ...any) {
		issues = append(issues, ConfigIssue{Line: line, Key: key, Msg: fmt.Sprintf(format, a...), File: file})
	}
	root, err := ParseConfigYAML(data)
	if err != nil {
		if ye, ok := err.(*YAMLError); ok {
			add(ye.Line, "", "%s", ye.Msg)
		} else {
			add(1, "", "%s", err.Error())
		}
		return out, issues
	}
	if root.Kind != YMap {
		add(root.Line, "", "the user config must be a map of keys (key: value)")
		return out, issues
	}
	for _, k := range root.Keys {
		switch {
		case slices.Contains(repoOnlyKeys, k):
			add(root.KeyLine[k], k, "%s is set per repository, in its %s, not in the user config", k, SpecSyncConfigPath)
		case !slices.Contains(userTopKeys, k):
			add(root.KeyLine[k], k, "unknown key %q in the user config%s", k, didYouMean(k, userTopKeys))
		}
	}
	if top := sectionsOf(root, "", add); top != nil {
		out.layers = append(out.layers, configLayer{source: SourceUser, node: top})
	}
	if ws := root.Get("workspaces"); ws != nil {
		if layer, rootName := matchWorkspace(ws, root.KeyLine["workspaces"], repoRoot, add); layer != nil {
			out.layers = append(out.layers, configLayer{source: SourceWorkspace + rootName, node: layer})
			out.workspace = rootName
		}
	}
	return out, issues
}

// sectionsOf copies the layered sections of n into a new map, checking each
// with the same rules as the repository file. It is nil when n sets none.
func sectionsOf(n *YNode, where string, add addIssue) *YNode {
	out := &YNode{Kind: YMap, Line: n.Line, Map: map[string]*YNode{}, KeyLine: map[string]int{}}
	scratch := baseWays()
	for _, sec := range layeredSections {
		c := n.Get(sec)
		if c == nil {
			continue
		}
		if c.Kind != YMap {
			add(n.KeyLine[sec], where+sec, "%s must be a map", sec)
			continue
		}
		for _, k := range c.Keys {
			if !slices.Contains(sectionKeys[sec], k) {
				add(c.KeyLine[k], where+sec+"."+k, "unknown key %q in %s%s", k, sec, didYouMean(k, sectionKeys[sec]))
			}
		}
		scratch.readSection(sec, c, add)
		out.Keys = append(out.Keys, sec)
		out.Map[sec] = c
		out.KeyLine[sec] = n.KeyLine[sec]
	}
	if len(out.Keys) == 0 {
		return nil
	}
	return out
}

// matchWorkspace checks every workspace entry and returns the sections of the
// deepest one whose root holds repoRoot's main checkout, and that root as written.
func matchWorkspace(ws *YNode, line int, repoRoot string, add addIssue) (*YNode, string) {
	if ws.Kind != YList {
		add(line, "workspaces", "workspaces must be a list of entries, each with a root")
		return nil, ""
	}
	repo := canonicalPath(mainCheckout(repoRoot))
	var best *YNode
	bestRoot, bestLen := "", -1
	for _, e := range ws.List {
		if e.Kind != YMap {
			add(e.Line, "workspaces", "a workspace entry must be a map with a root")
			continue
		}
		allowed := append([]string{"root"}, layeredSections...)
		for _, k := range e.Keys {
			switch {
			case slices.Contains(repoOnlyKeys, k):
				add(e.KeyLine[k], "workspaces."+k, "%s is set per repository, in its %s, not in a workspace", k, SpecSyncConfigPath)
			case !slices.Contains(allowed, k):
				add(e.KeyLine[k], "workspaces."+k, "unknown key %q in a workspace%s", k, didYouMean(k, allowed))
			}
		}
		raw := e.Str("root")
		if raw == "" {
			add(e.Line, "workspaces.root", "a workspace entry has no root")
			continue
		}
		dir := expandHome(raw)
		if !filepath.IsAbs(dir) {
			add(e.KeyLine["root"], "workspaces.root", "workspace root %q must be absolute, or start with ~/ or $VAR", raw)
			continue
		}
		sections := sectionsOf(e, "workspaces.", add)
		dir = canonicalPath(dir)
		if repo == "" || !within(repo, dir) || len(dir) <= bestLen {
			continue
		}
		best, bestRoot, bestLen = sections, raw, len(dir)
	}
	if best == nil {
		return nil, ""
	}
	return best, bestRoot
}

// canonicalPath is p made absolute, with symlinks resolved when it exists.
func canonicalPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

// within reports whether path is dir or below it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// mergeLayers builds one config map from the layers, lowest first, with the
// repository file on top. Within a layered section each key is taken from the
// highest layer that sets it; a list replaces, it never merges. Keys outside
// the layered sections come from the repository file alone.
func mergeLayers(layers []configLayer, repo *YNode) (*YNode, map[string]string) {
	merged := &YNode{Kind: YMap, Line: 1, Map: map[string]*YNode{}, KeyLine: map[string]int{}}
	sources := map[string]string{}
	put := func(sec string, n *YNode, source string) {
		dst := merged.Map[sec]
		if dst == nil {
			dst = &YNode{Kind: YMap, Line: n.Line, Map: map[string]*YNode{}, KeyLine: map[string]int{}}
			merged.Keys = append(merged.Keys, sec)
			merged.Map[sec] = dst
			merged.KeyLine[sec] = n.Line
		}
		for _, k := range n.Keys {
			if _, seen := dst.Map[k]; !seen {
				dst.Keys = append(dst.Keys, k)
			}
			dst.Map[k] = n.Map[k]
			dst.KeyLine[k] = n.KeyLine[k]
			sources[sec+"."+k] = source
		}
	}
	for _, l := range layers {
		for _, sec := range l.node.Keys {
			put(sec, l.node.Map[sec], l.source)
		}
	}
	if repo != nil {
		for _, k := range repo.Keys {
			c := repo.Map[k]
			if slices.Contains(layeredSections, k) && c.Kind == YMap {
				put(k, c, SourceRepo)
				continue
			}
			if _, seen := merged.Map[k]; !seen {
				merged.Keys = append(merged.Keys, k)
			}
			merged.Map[k] = c
			merged.KeyLine[k] = repo.KeyLine[k]
			sources[k] = SourceRepo
		}
	}
	return merged, sources
}

// layerSources records the repository file as the source of every key it sets.
func layerSources(repo *YNode) map[string]string {
	if repo == nil {
		return nil
	}
	_, sources := mergeLayers(nil, repo)
	return sources
}
