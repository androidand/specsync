package specsync

import (
	"strings"
	"testing"
)

func TestOrcaStatusDefaultsOff(t *testing.T) {
	w, issues := ParseWays(nil)
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	if w.Orca.Project() {
		t.Fatal("projection must be off unless orca.status: project")
	}
	if _, ok := w.Orca.StatusFor("in-review"); !ok {
		t.Fatal("the default map still answers when asked")
	}
}

func TestOrcaStatusDefaultMap(t *testing.T) {
	w, _ := ParseWays([]byte("orca: {status: project}\n"))
	if !w.Orca.Project() {
		t.Fatal("orca.status: project should turn projection on")
	}
	want := map[string]string{
		"backlog": "todo", "active": "in-progress", "blocked": "in-progress",
		"auto": "in-progress", "in-review": "in-review",
		"complete": "completed", "archived": "completed", "shipped": "completed",
	}
	for stage, status := range want {
		if got, ok := w.Orca.StatusFor(stage); !ok || got != status {
			t.Errorf("StatusFor(%q) = %q, %v; want %q", stage, got, ok, status)
		}
	}
	if _, ok := w.Orca.StatusFor("awaiting-legal"); ok {
		t.Error("a custom stage has no default status and must not be projected")
	}
}

func TestOrcaStatusMapOverride(t *testing.T) {
	w, issues := ParseWays([]byte("orca:\n  status: project\n  status_map:\n    blocked: todo\n    in-review: review-queue\n"))
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	if got, _ := w.Orca.StatusFor("blocked"); got != "todo" {
		t.Errorf("blocked = %q, want todo", got)
	}
	if got, _ := w.Orca.StatusFor("in-review"); got != "review-queue" {
		t.Errorf("a custom Orca status id must be accepted, got %q", got)
	}
	if got, _ := w.Orca.StatusFor("active"); got != "in-progress" {
		t.Errorf("an entry not overridden keeps its default, got %q", got)
	}
}

func TestOrcaStatusConfigErrors(t *testing.T) {
	cases := []struct {
		name, yaml, key, mention string
	}{
		{"misspelled stage", "orca:\n  status_map:\n    actve: in-progress\n", "orca.status_map.actve", "actve"},
		{"value is not a status id", "orca:\n  status_map:\n    active: In Progress\n", "orca.status_map.active", "In Progress"},
		{"empty value", "orca:\n  status_map:\n    active: \"\"\n", "orca.status_map.active", "active"},
		{"bad mode", "orca: {status: sometimes}\n", "orca.status", "sometimes"},
		{"unknown key", "orca: {statuss: project}\n", "orca.statuss", "statuss"},
		{"status_map not a map", "orca:\n  status_map: [a, b]\n", "orca.status_map", "map"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, issues := ParseWays([]byte(c.yaml))
			for _, is := range issues {
				if is.Key == c.key && strings.Contains(is.Msg, c.mention) {
					return
				}
			}
			t.Fatalf("want an issue on %q mentioning %q, got %+v", c.key, c.mention, issues)
		})
	}
}
