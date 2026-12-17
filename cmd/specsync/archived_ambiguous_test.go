package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSyncDryRunSkipsArchivedChangeWithClosedDuplicates: a dry run reads the
// marker search for real, so it prints the same skip note a real run would
// and exits 0 for an archived change whose duplicate issues are all closed,
// while an active change with the same duplicates still fails the run.
func TestSyncDryRunSkipsArchivedChangeWithClosedDuplicates(t *testing.T) {
	bin := buildSpecsyncBinary(t)

	// A fake gh: every marker search finds two closed issues carrying the
	// marker of the slug it searched for; anything else prints nothing.
	ghDir := t.TempDir()
	script := `#!/bin/sh
case "$*" in
  *"issue list"*)
    slug=$(printf '%s\n' "$*" | sed -n 's/.*specsync:change=\([a-z-]*\).*/\1/p')
    printf '[{"number":1,"url":"https://github.com/example/demo/issues/1","state":"CLOSED","body":"<!-- specsync:change=%s -->"},{"number":2,"url":"https://github.com/example/demo/issues/2","state":"CLOSED","body":"<!-- specsync:change=%s -->"}]\n' "$slug" "$slug"
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(ghDir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	run := func(changeDir string) (string, error) {
		dir := t.TempDir()
		d := filepath.Join(dir, "openspec", "changes", changeDir)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "proposal.md"), []byte("# Old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bin, "sync", "-dry-run", "-all", "-repo", "example/demo")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	out, err := run(filepath.Join("archive", "2026-01-02-old-change"))
	if err != nil {
		t.Fatalf("archived change with all-closed duplicates failed the run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "1 skipped") || !strings.Contains(out, "issues/1") || !strings.Contains(out, "issues/2") {
		t.Errorf("no skip note naming both issues:\n%s", out)
	}
	if strings.Contains(out, "failed") {
		t.Errorf("skip reported as a failure:\n%s", out)
	}

	out, err = run("old-change")
	if err == nil {
		t.Fatalf("active change with ambiguous marker exited 0:\n%s", out)
	}
	if !strings.Contains(out, "ambiguous marker") {
		t.Errorf("active change does not report the ambiguous marker:\n%s", out)
	}
}
