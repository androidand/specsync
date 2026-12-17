package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The issue type config comes from the repo that owns the run's openspec/
// directory, not the current directory's.
func TestKindConfigFollowsTheOpenSpecRoot(t *testing.T) {
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "openspec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "openspec", "specsync.yml"), []byte("issue_types:\n  epic: Feature\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	saved := specRootDir
	t.Cleanup(func() { specRootDir = saved })
	specRootDir = filepath.Join(other, "openspec")
	if got := kindConfig().TypeFor("epic"); got != "Feature" {
		t.Fatalf("epic type = %q, want Feature from -openspec's repo", got)
	}
}
