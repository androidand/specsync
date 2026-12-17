package specsync

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// The kinds specsync gives the issues it creates. They are provider-neutral: a
// provider maps a kind to one of its own work-item types, or, without one, to
// a kind label under the -labels opt-in.
const (
	KindEpic     = "epic"
	KindBug      = "bug"
	KindTask     = "task"
	KindFollowup = "followup"
)

// Kinds lists every kind, in the order config and docs name them.
var Kinds = []string{KindEpic, KindBug, KindTask, KindFollowup}

var defaultKindTypes = map[string]string{KindEpic: "Epic", KindBug: "Bug", KindTask: "Task", KindFollowup: "Task"}

var defaultKindLabels = map[string]string{KindEpic: "type:epic", KindBug: "kind:bug", KindTask: "kind:task", KindFollowup: "kind:followup"}

// KindConfig maps kinds to type names and kind labels: GitHub's built-in type
// names and specsync's labels by default, overridden by the issue_types: and
// kind_labels: sections of openspec/specsync.yml. The zero value is the
// defaults.
type KindConfig struct {
	NoTypes bool              // issue_types: none — never set a type
	Types   map[string]string // kind → type name; "" (none) means no type for that kind
	Labels  map[string]string // kind → kind label
}

// TypeFor returns the one type name kind maps to, or "" for none.
func (k KindConfig) TypeFor(kind string) string {
	if k.NoTypes {
		return ""
	}
	if t, ok := k.Types[kind]; ok {
		return t
	}
	return defaultKindTypes[kind]
}

// LabelFor returns the kind label for kind.
func (k KindConfig) LabelFor(kind string) string {
	if l, ok := k.Labels[kind]; ok {
		return l
	}
	return defaultKindLabels[kind]
}

// IsKind reports whether an issue is of kind: its type is the type kind maps
// to, it carries kind's label (written by specsync before types, or under the
// label opt-in), or, for an epic, its body starts with the epic marker.
func (k KindConfig) IsKind(kind, itemType string, labels []string, body string) bool {
	if t := k.TypeFor(kind); t != "" && strings.EqualFold(itemType, t) {
		return true
	}
	if l := k.LabelFor(kind); l != "" && slices.Contains(labels, l) {
		return true
	}
	return kind == KindEpic && hasEpicMarker(body)
}

// ParseKind validates a kind name given on the command line ("" is no kind).
func ParseKind(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || slices.Contains(Kinds, s) {
		return s, nil
	}
	return "", fmt.Errorf("unknown kind %q: use %s", s, strings.Join(Kinds, ", "))
}

// KindTyper is an optional WorkProvider capability for trackers with native
// work-item types. A provider with it sets WorkItem.Kind's type itself when it
// creates an item. A provider without it ignores Kind, and callers keep the
// label behaviour they had before types.
type KindTyper interface {
	// ClassifyKind returns how a new item of kind is classified: the type it
	// gets (the exactly mapped name, "" when the container does not offer it),
	// and the kind label it gets instead ("" unless labels is the -labels
	// opt-in and there is no type).
	ClassifyKind(ctx context.Context, kind string, labels bool) (itemType, label string)
}

// readKinds reads the issue_types: and kind_labels: sections.
func (w *Ways) readKinds(root *YNode, add addIssue) {
	if n := root.Get("issue_types"); n != nil {
		line := root.KeyLine["issue_types"]
		switch {
		case n.Kind == YScalar && n.Scalar == "none":
			w.Kinds.NoTypes = true
		case n.Kind == YMap:
			w.Kinds.Types = readKindMap("issue_types", n, add, func(v string) string {
				if v == "none" {
					return ""
				}
				return v
			})
		default:
			add(line, "issue_types", "issue_types must be none or a map of kind: type name (kinds: %s)", strings.Join(Kinds, ", "))
		}
	}
	if n := root.Get("kind_labels"); n != nil {
		if n.Kind != YMap {
			add(root.KeyLine["kind_labels"], "kind_labels", "kind_labels must be a map of kind: label (kinds: %s)", strings.Join(Kinds, ", "))
			return
		}
		w.Kinds.Labels = readKindMap("kind_labels", n, add, func(v string) string { return v })
	}
}

func readKindMap(sec string, n *YNode, add addIssue, value func(string) string) map[string]string {
	out := map[string]string{}
	for _, k := range n.Keys {
		v := n.Get(k)
		switch {
		case !slices.Contains(Kinds, k):
			add(n.KeyLine[k], sec+"."+k, "unknown kind %q in %s%s", k, sec, didYouMean(k, Kinds))
		case v.Kind != YScalar || strings.TrimSpace(v.Scalar) == "":
			add(n.KeyLine[k], sec+"."+k, "%s.%s must be a name", sec, k)
		default:
			out[k] = value(strings.TrimSpace(v.Scalar))
		}
	}
	return out
}
