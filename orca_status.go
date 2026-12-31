package specsync

import (
	"regexp"
	"slices"
)

// OrcaConfig is the `orca:` section: whether a change's stage is projected
// onto the Orca workspace's board status, and the map that does it.
type OrcaConfig struct {
	// Status is "off" (default) or "project".
	Status string
	// StatusMap holds the overrides from `orca.status_map`, stage to status id.
	StatusMap map[string]string
}

// defaultOrcaStatusMap maps a stage to Orca's built-in workspace status ids.
// A stage that is not here (a custom one) is not projected.
var defaultOrcaStatusMap = map[string]string{
	"backlog":   "todo",
	"active":    "in-progress",
	"blocked":   "in-progress",
	"auto":      "in-progress",
	"in-review": "in-review",
	"complete":  "completed",
	"archived":  "completed",
	"shipped":   "completed",
}

// orcaStatusID is the shape of an Orca status id. Orca allows custom statuses,
// so the ids are not an enum; the shape still rejects "In Progress".
var orcaStatusID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Project reports whether the stage is projected onto the workspace status.
func (c OrcaConfig) Project() bool { return c.Status == "project" }

// StatusFor returns the Orca status id for a stage, and false when the stage
// has none (a custom stage with no override).
func (c OrcaConfig) StatusFor(stage string) (string, bool) {
	if s, ok := c.StatusMap[stage]; ok {
		return s, true
	}
	s, ok := defaultOrcaStatusMap[stage]
	return s, ok
}

// readOrca reads the `orca:` section. Every problem names the key and its line.
func (w *Ways) readOrca(n *YNode, add addIssue) {
	switch v := n.Str("status"); v {
	case "", "off", "project":
		w.Orca.Status = v
	default:
		add(n.KeyLine["status"], "orca.status", "status must be off or project, got %q", v)
	}
	m := n.Get("status_map")
	if m == nil {
		return
	}
	if m.Kind != YMap {
		add(n.KeyLine["status_map"], "orca.status_map", "status_map must be a map of stage: status id")
		return
	}
	stages := slices.Sorted(mapKeys(defaultOrcaStatusMap))
	for _, k := range m.Keys {
		key := "orca.status_map." + k
		if _, ok := defaultOrcaStatusMap[k]; !ok {
			add(m.KeyLine[k], key, "unknown stage %q%s", k, didYouMean(k, stages))
			continue
		}
		v := m.Str(k)
		if !orcaStatusID.MatchString(v) {
			add(m.KeyLine[k], key, "%q is not an Orca status id for stage %s (lowercase letters, digits and hyphens, like in-progress)", v, k)
			continue
		}
		if w.Orca.StatusMap == nil {
			w.Orca.StatusMap = map[string]string{}
		}
		w.Orca.StatusMap[k] = v
	}
}

func mapKeys(m map[string]string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
