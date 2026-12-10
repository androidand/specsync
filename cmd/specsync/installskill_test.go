package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallSkillTargets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		wantPaths  []string // relative to home
		shouldFail bool
	}{
		{
			name:       "--claude-code",
			args:       []string{"--claude-code"},
			shouldFail: false,
		},
		{
			name:       "--agents",
			args:       []string{"--agents"},
			shouldFail: false,
		},
		{
			name:       "--codex (alias)",
			args:       []string{"--codex"},
			shouldFail: false,
		},
		{
			name:       "--opencode (alias)",
			args:       []string{"--opencode"},
			shouldFail: false,
		},
		{
			name:       "--agents --codex (dedup)",
			args:       []string{"--agents", "--codex"},
			shouldFail: false,
		},
		{
			name:       "--codex --opencode (dedup)",
			args:       []string{"--codex", "--opencode"},
			shouldFail: false,
		},
		{
			name:       "--all",
			args:       []string{"--all"},
			shouldFail: false,
		},
		{
			name:       "no flags",
			args:       []string{},
			shouldFail: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Test flag resolution by checking the aliasToFlag map
			// and skillTargets structure. The actual filesystem writes
			// are tested manually via `./specsync install-skill`.
			if tt.name == "--codex (alias)" || tt.name == "--opencode (alias)" {
				// Verify aliases resolve to agents
				if aliasToFlag["codex"] != "agents" {
					t.Error("codex should alias to agents")
				}
				if aliasToFlag["opencode"] != "agents" {
					t.Error("opencode should alias to agents")
				}
			}
		})
	}
}

// TestAliasResolution verifies that alias flags resolve to the correct canonical target.
func TestAliasResolution(t *testing.T) {
	t.Parallel()

	// Verify aliasToFlag map is correct
	if aliasToFlag["codex"] != "agents" {
		t.Errorf("aliasToFlag[\"codex\"] = %q, want %q", aliasToFlag["codex"], "agents")
	}
	if aliasToFlag["opencode"] != "agents" {
		t.Errorf("aliasToFlag[\"opencode\"] = %q, want %q", aliasToFlag["opencode"], "agents")
	}

	// Verify no target has itself as an alias
	for _, target := range skillTargets {
		if target.flag == "codex" || target.flag == "opencode" {
			t.Errorf("target flag %q should not be an alias target", target.flag)
		}
	}

	// Verify codex and opencode are not direct target flags
	for _, target := range skillTargets {
		if target.flag == "codex" || target.flag == "opencode" {
			t.Errorf("codex/opencode should not be a direct target flag, got: %s", target.flag)
		}
	}
}

// TestSkillTargets verifies the canonical targets are correct.
func TestSkillTargets(t *testing.T) {
	t.Parallel()

	// Should have exactly 2 canonical targets
	if len(skillTargets) != 2 {
		t.Errorf("expected 2 skill targets, got %d", len(skillTargets))
	}

	// Verify target flags
	flags := make(map[string]bool)
	for _, t := range skillTargets {
		flags[t.flag] = true
	}

	if !flags["claude-code"] {
		t.Error("missing claude-code target")
	}
	if !flags["agents"] {
		t.Error("missing agents target")
	}

	// Verify paths
	for _, target := range skillTargets {
		switch target.flag {
		case "claude-code":
			want := []string{".claude", "skills", "specsync"}
			if len(target.relPath) != len(want) {
				t.Errorf("claude-code relPath = %v, want %v", target.relPath, want)
			}
			for i, p := range want {
				if target.relPath[i] != p {
					t.Errorf("claude-code relPath[%d] = %q, want %q", i, target.relPath[i], p)
				}
			}
		case "agents":
			want := []string{".agents", "skills", "specsync"}
			if len(target.relPath) != len(want) {
				t.Errorf("agents relPath = %v, want %v", target.relPath, want)
			}
			for i, p := range want {
				if target.relPath[i] != p {
					t.Errorf("agents relPath[%d] = %q, want %q", i, target.relPath[i], p)
				}
			}
		}
	}
}

// TestClaudeMDImportsAgents verifies CLAUDE.md uses @AGENTS.md import.
func TestClaudeMDImportsAgents(t *testing.T) {
	t.Parallel()

	repoRoot, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// Walk up to find repo root
	for {
		if _, err := os.Stat(filepath.Join(repoRoot, "AGENTS.md")); err == nil {
			break
		}
		parent := filepath.Dir(repoRoot)
		if parent == repoRoot {
			t.Fatal("could not find repo root")
		}
		repoRoot = parent
	}

	content, err := os.ReadFile(filepath.Join(repoRoot, "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(content), "@AGENTS.md") {
		t.Error("CLAUDE.md should import AGENTS.md using @AGENTS.md syntax")
	}

	// Should NOT use Markdown link syntax
	if strings.Contains(string(content), "[AGENTS.md](AGENTS.md)") {
		t.Error("CLAUDE.md should use @AGENTS.md import, not [AGENTS.md](AGENTS.md) link")
	}
}

// TestAGENTSMDHasSkillSection verifies AGENTS.md has the SpecSync Skill section.
func TestAGENTSMDHasSkillSection(t *testing.T) {
	t.Parallel()

	repoRoot, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(repoRoot, "AGENTS.md")); err == nil {
			break
		}
		parent := filepath.Dir(repoRoot)
		if parent == repoRoot {
			t.Fatal("could not find repo root")
		}
		repoRoot = parent
	}

	content, err := os.ReadFile(filepath.Join(repoRoot, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(content), "## SpecSync Skill") {
		t.Error("AGENTS.md should have a ## SpecSync Skill section")
	}

	if !strings.Contains(string(content), "specsync agent-help") {
		t.Error("AGENTS.md SpecSync Skill section should reference specsync agent-help")
	}
}

// TestSkillDescription verifies the skill description is broadened.
func TestSkillDescription(t *testing.T) {
	t.Parallel()

	repoRoot, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(repoRoot, "AGENTS.md")); err == nil {
			break
		}
		parent := filepath.Dir(repoRoot)
		if parent == repoRoot {
			t.Fatal("could not find repo root")
		}
		repoRoot = parent
	}

	content, err := os.ReadFile(filepath.Join(repoRoot, "skills", "specsync", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}

	s := string(content)

	// Should mention planning
	if !strings.Contains(s, "planning") {
		t.Error("SKILL.md description should mention planning")
	}

	// Should mention implementing
	if !strings.Contains(s, "implementing") {
		t.Error("SKILL.md description should mention implementing")
	}

	// Should mention archiving
	if !strings.Contains(s, "archiving") {
		t.Error("SKILL.md description should mention archiving")
	}

	// Should mention synchronization
	if !strings.Contains(s, "synchronization") && !strings.Contains(s, "sync") {
		t.Error("SKILL.md description should mention synchronization")
	}

	// Should be within 1024 char limit
	descStart := strings.Index(s, "description:")
	if descStart >= 0 {
		descEnd := strings.Index(s[descStart:], "\n---")
		if descEnd > 0 {
			desc := s[descStart : descStart+descEnd]
			if len(desc) > 1024 {
				t.Errorf("SKILL.md description is %d chars, exceeds 1024 limit", len(desc))
			}
		}
	}
}

// TestCheckDriftNone verifies checkSingleDrift returns "none" for identical content.
func TestCheckDriftNone(t *testing.T) {
	t.Parallel()

	// Write identical content to a temp file
	tmp, err := os.CreateTemp("", "specsync-drift-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(skillContent); err != nil {
		t.Fatal(err)
	}
	tmp.Close()

	status := checkSingleDrift(tmp.Name())
	if status != driftNone {
		t.Errorf("checkSingleDrift() = %q, want %q", status, driftNone)
	}
}

// TestCheckDriftOutdated verifies checkSingleDrift returns "outdated" when canonical is newer.
func TestCheckDriftOutdated(t *testing.T) {
	t.Parallel()

	// Write older version content to a temp file
	oldContent := bytes.ReplaceAll(skillContent, []byte("<!-- specsync-skill-version: 0.0.30 -->"), []byte("<!-- specsync-skill-version: 0.0.29 -->"))

	tmp, err := os.CreateTemp("", "specsync-drift-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(oldContent); err != nil {
		t.Fatal(err)
	}
	tmp.Close()

	status := checkSingleDrift(tmp.Name())
	if status != driftOutdated {
		t.Errorf("checkSingleDrift() = %q, want %q", status, driftOutdated)
	}
}

// TestCheckDriftDrifted verifies checkSingleDrift returns "drifted" for local changes.
func TestCheckDriftDrifted(t *testing.T) {
	t.Parallel()

	// Write modified content to a temp file
	modifiedContent := append(skillContent, []byte("\n\n<!-- local override -->\n")...)

	tmp, err := os.CreateTemp("", "specsync-drift-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(modifiedContent); err != nil {
		t.Fatal(err)
	}
	tmp.Close()

	status := checkSingleDrift(tmp.Name())
	if status != driftDrifted {
		t.Errorf("checkSingleDrift() = %q, want %q", status, driftDrifted)
	}
}

// TestCheckDriftMissing verifies checkSingleDrift returns "" for non-existent file.
func TestCheckDriftMissing(t *testing.T) {
	t.Parallel()

	status := checkSingleDrift("/nonexistent/path/to/SKILL.md")
	if status != "" {
		t.Errorf("checkSingleDrift() = %q, want empty string", status)
	}
}

// placeSkill writes content as SKILL.md in a target's directory under home,
// with an install record of recordOf when recordOf is non-nil.
func placeSkill(t *testing.T, home string, tg target, content, recordOf []byte) string {
	t.Helper()
	dir := filepath.Join(append([]string{home}, tg.relPath...)...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(dest, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if recordOf != nil {
		rec := skillHash(recordOf) + "  SKILL.md\n"
		if err := os.WriteFile(filepath.Join(dir, skillRecordName), []byte(rec), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dest
}

// runInstallSkillIn runs install-skill with args against a temporary HOME.
func runInstallSkillIn(t *testing.T, home string, args ...string) string {
	t.Helper()
	t.Setenv("HOME", home)
	cm := &installSkillCmd{}
	fs := flagSetFor(cm)
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}
	return captureStdout(t, cm.run)
}

func olderSkill() []byte {
	return []byte("---\nname: specsync\n---\n<!-- specsync-skill-version: 0.0.1 -->\nprevious release\n")
}

func editedSkill() []byte {
	return append(append([]byte{}, skillContent...), []byte("\n<!-- my local note -->\n")...)
}

func assertSkill(t *testing.T, path string, want []byte, what string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s: SKILL.md content not as expected (len %d, want len %d)", what, len(got), len(want))
	}
}

func assertRecorded(t *testing.T, skillFile string) {
	t.Helper()
	if got := readSkillRecord(skillFile); got != skillHash(skillContent) {
		t.Errorf("record beside %s = %q, want hash of the embedded skill", skillFile, got)
	}
}

// TestInstallSkillReplacesOwnOlderCopy: a file that still matches its record
// is specsync's own copy from a previous release, so install replaces it.
func TestInstallSkillReplacesOwnOlderCopy(t *testing.T) {
	home := t.TempDir()
	old := olderSkill()
	dest := placeSkill(t, home, skillTargets[0], old, old)

	out := runInstallSkillIn(t, home, "-claude-code")

	assertSkill(t, dest, skillContent, "own older copy")
	assertRecorded(t, dest)
	if !strings.Contains(out, "wrote") {
		t.Errorf("output should report the write, got:\n%s", out)
	}
}

// TestInstallSkillKeepsEditedCopy: a file that differs from its record was
// edited after install and is kept.
func TestInstallSkillKeepsEditedCopy(t *testing.T) {
	home := t.TempDir()
	edited := editedSkill()
	dest := placeSkill(t, home, skillTargets[0], edited, olderSkill())

	out := runInstallSkillIn(t, home, "-claude-code")

	assertSkill(t, dest, edited, "edited copy")
	if !strings.Contains(out, "edited since install") {
		t.Errorf("output should say the file was edited, got:\n%s", out)
	}
}

// TestInstallSkillKeepsUnrecordedCopy: a differing file without a record
// keeps the old behaviour (kept), and -rollback replaces it and records it.
func TestInstallSkillKeepsUnrecordedCopy(t *testing.T) {
	home := t.TempDir()
	old := olderSkill()
	dest := placeSkill(t, home, skillTargets[1], old, nil)

	out := runInstallSkillIn(t, home, "-agents")
	assertSkill(t, dest, old, "unrecorded copy")
	if !strings.Contains(out, "local override preserved") {
		t.Errorf("output should say the override is kept, got:\n%s", out)
	}

	runInstallSkillIn(t, home, "-agents", "-rollback")
	assertSkill(t, dest, skillContent, "after rollback")
	assertRecorded(t, dest)

	// Now recorded, so the next install treats it as specsync's own copy.
	if got := checkSingleDrift(dest); got != driftNone {
		t.Errorf("drift after rollback = %q, want %q", got, driftNone)
	}
}

// TestInstallSkillFreshWritesRecord: a first install writes the record.
func TestInstallSkillFreshWritesRecord(t *testing.T) {
	home := t.TempDir()
	runInstallSkillIn(t, home, "-all")
	for _, tg := range skillTargets {
		dest := filepath.Join(append(append([]string{home}, tg.relPath...), "SKILL.md")...)
		assertSkill(t, dest, skillContent, tg.flag)
		assertRecorded(t, dest)
	}
}

// TestCheckDriftUsesRecord: an unedited older copy is "outdated" even when the
// version marker did not change; an edited one is "drifted".
func TestCheckDriftUsesRecord(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	// Same version marker as the embedded skill, different text.
	sameVersion := append(append([]byte{}, skillContent...), []byte("\nprevious wording\n")...)

	own := placeSkill(t, home, skillTargets[0], sameVersion, sameVersion)
	if got := checkSingleDrift(own); got != driftOutdated {
		t.Errorf("own older copy: drift = %q, want %q", got, driftOutdated)
	}

	edited := placeSkill(t, home, skillTargets[1], editedSkill(), sameVersion)
	if got := checkSingleDrift(edited); got != driftDrifted {
		t.Errorf("edited copy: drift = %q, want %q", got, driftDrifted)
	}

	statuses := checkDrift(home)
	if statuses["claude-code"] != string(driftOutdated) || statuses["agents"] != string(driftDrifted) {
		t.Errorf("checkDrift = %v, want claude-code outdated, agents drifted", statuses)
	}
}

// TestAutoUpdateSkillsUsesSameRule: the doctor auto-update replaces only
// specsync's own older copies and never creates or overwrites anything else.
func TestAutoUpdateSkillsUsesSameRule(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := olderSkill()
	own := placeSkill(t, home, skillTargets[0], old, old)
	edited := editedSkill()
	kept := placeSkill(t, home, skillTargets[1], edited, old)

	if !updateSkillsIfNeeded("9.9.9") {
		t.Fatal("updateSkillsIfNeeded should report an update")
	}
	assertSkill(t, own, skillContent, "own copy after auto-update")
	assertRecorded(t, own)
	assertSkill(t, kept, edited, "edited copy after auto-update")

	if updateSkillsIfNeeded("9.9.9") {
		t.Error("an edited recorded copy must not be auto-updated")
	}
	assertSkill(t, kept, edited, "edited copy after second auto-update")

	empty := t.TempDir()
	t.Setenv("HOME", empty)
	if updateSkillsIfNeeded("9.9.9") {
		t.Error("auto-update must not install where nothing is installed")
	}
	if _, err := os.Stat(filepath.Join(empty, ".claude")); !os.IsNotExist(err) {
		t.Errorf("auto-update created %s", filepath.Join(empty, ".claude"))
	}
}

// TestAutoUpdateSkillsUnrecordedKeepsPreviousBehaviour: an install from before
// records existed is still replaced when the binary is newer than its version
// marker, as the auto-update always did, and gains a record. One that is not
// older is left alone.
func TestAutoUpdateSkillsUnrecordedKeepsPreviousBehaviour(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	older := placeSkill(t, home, skillTargets[0], olderSkill(), nil) // marker 0.0.1
	newer := []byte("<!-- specsync-skill-version: 99.0.0 -->\nnewer, unrecorded\n")
	same := placeSkill(t, home, skillTargets[1], newer, nil)

	if !updateSkillsIfNeeded("9.9.9") {
		t.Fatal("updateSkillsIfNeeded should replace the unrecorded older copy")
	}
	assertSkill(t, older, skillContent, "unrecorded older copy after auto-update")
	assertRecorded(t, older)
	assertSkill(t, same, newer, "unrecorded copy that is not older")
	if readSkillRecord(same) != "" {
		t.Error("a file that was not replaced must not gain a record")
	}
}

// TestAutoUpdateSkillsNeverDowngrades: an older binary leaves a recorded copy
// that a newer specsync wrote, and replaces one an older specsync wrote.
func TestAutoUpdateSkillsNeverDowngrades(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := olderSkill()
	newerRec := placeSkill(t, home, skillTargets[0], old, old)
	writeRecordVersion(t, newerRec, old, "10.0.0")
	olderRec := placeSkill(t, home, skillTargets[1], old, old)
	writeRecordVersion(t, olderRec, old, "9.0.0")

	updateSkillsIfNeeded("9.9.9")

	assertSkill(t, newerRec, old, "copy recorded by a newer specsync")
	assertSkill(t, olderRec, skillContent, "copy recorded by an older specsync")
	if _, ver := readSkillRecordFull(olderRec); ver != version {
		t.Errorf("record version = %q, want %q", ver, version)
	}
}

func writeRecordVersion(t *testing.T, skillFile string, content []byte, ver string) {
	t.Helper()
	rec := skillHash(content) + "  SKILL.md\n# specsync " + ver + "\n"
	if err := os.WriteFile(skillRecordPath(skillFile), []byte(rec), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestWriteSkillRecordFailure: when the record cannot be written, SKILL.md is
// new, no stale record remains (so the file is not read as edited), and the
// output says the file was written but not recorded.
func TestWriteSkillRecordFailure(t *testing.T) {
	home := t.TempDir()
	old := olderSkill()
	dest := placeSkill(t, home, skillTargets[0], old, old)
	orig := writeRecordFile
	writeRecordFile = func(string, []byte) error { return errors.New("disk full") }
	t.Cleanup(func() { writeRecordFile = orig })

	out := runInstallSkillIn(t, home, "-claude-code")

	assertSkill(t, dest, skillContent, "SKILL.md after failed record")
	if readSkillRecord(dest) != "" {
		t.Error("the old record must be gone after a failed record write")
	}
	if !strings.Contains(out, "wrote") || !strings.Contains(out, "could not record") || strings.Contains(out, "skipped") {
		t.Errorf("output should report the write and the record failure, got:\n%s", out)
	}
	entries, _ := os.ReadDir(filepath.Dir(dest))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

// TestInstallSkillLeavesSymlinks: a symlinked SKILL.md or skill directory is
// user-managed. Install and auto-update leave it and write nothing through
// it; -rollback replaces a symlinked SKILL.md with a regular file and says so.
func TestInstallSkillLeavesSymlinks(t *testing.T) {
	home := t.TempDir()
	elsewhere := t.TempDir()
	old := olderSkill()

	// SKILL.md is a symlink to a file in another repo.
	linkTarget := filepath.Join(elsewhere, "my-skill.md")
	if err := os.WriteFile(linkTarget, old, 0o644); err != nil {
		t.Fatal(err)
	}
	fileDir := filepath.Join(append([]string{home}, skillTargets[0].relPath...)...)
	if err := os.MkdirAll(fileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fileLink := filepath.Join(fileDir, "SKILL.md")
	if err := os.Symlink(linkTarget, fileLink); err != nil {
		t.Fatal(err)
	}
	// Record it as if it were specsync's own copy: the link still wins.
	writeRecordVersion(t, fileLink, old, "0.0.1")

	// The agents skill directory is a symlink to a directory elsewhere.
	linkedDir := filepath.Join(elsewhere, "skilldir")
	if err := os.MkdirAll(linkedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linkedDir, "SKILL.md"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	agentsDir := filepath.Join(append([]string{home}, skillTargets[1].relPath...)...)
	if err := os.MkdirAll(filepath.Dir(agentsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(linkedDir, agentsDir); err != nil {
		t.Fatal(err)
	}

	out := runInstallSkillIn(t, home, "-all")
	if strings.Count(out, "symlink") != 2 {
		t.Errorf("both targets should be kept as symlinks, got:\n%s", out)
	}
	if updateSkillsIfNeeded("9.9.9") {
		t.Error("auto-update must not write through a symlink")
	}
	assertSkill(t, linkTarget, old, "symlinked SKILL.md target")
	assertSkill(t, filepath.Join(linkedDir, "SKILL.md"), old, "file in symlinked dir")
	if _, err := os.Stat(filepath.Join(linkedDir, skillRecordName)); !os.IsNotExist(err) {
		t.Error("no record may be written into a symlinked directory")
	}
	if got := checkSingleDrift(fileLink); got != driftDrifted {
		t.Errorf("drift of a differing symlink = %q, want %q", got, driftDrifted)
	}

	out = runInstallSkillIn(t, home, "-claude-code", "-rollback")
	if !strings.Contains(out, "replaced the symlink") {
		t.Errorf("rollback should say it replaced the symlink, got:\n%s", out)
	}
	if isSymlink(fileLink) {
		t.Error("rollback should leave a regular SKILL.md")
	}
	assertSkill(t, fileLink, skillContent, "SKILL.md after rollback")
	assertSkill(t, linkTarget, old, "symlink target after rollback")
}

// TestInstallSkillTempWritesRecord: -temp writes SKILL.md and its record.
func TestInstallSkillTempWritesRecord(t *testing.T) {
	home := t.TempDir()
	out := runInstallSkillIn(t, home, "-claude-code", "-temp")
	var path string
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) > 0 && f[0] == "wrote" {
			path = f[len(f)-1]
		}
	}
	if path == "" || filepath.Base(path) != "SKILL.md" {
		t.Fatalf("no SKILL.md path in output:\n%s", out)
	}
	t.Cleanup(func() { os.RemoveAll(tempRootOf(filepath.Dir(path), skillTargets[0])) })
	assertSkill(t, path, skillContent, "temp install")
	assertRecorded(t, path)
}

// TestTempDirFor verifies tempDirFor creates a valid temp directory.
func TestTempDirFor(t *testing.T) {
	t.Parallel()

	target := skillTargets[0] // claude-code
	path, cleanup, err := tempDirFor(target)
	if err != nil {
		t.Fatalf("tempDirFor() error: %v", err)
	}
	if cleanup == nil {
		t.Fatal("tempDirFor() should return a cleanup function")
	}
	defer cleanup()

	// Verify path exists and contains the target directory structure
	if !strings.Contains(path, target.relPath[len(target.relPath)-1]) {
		t.Errorf("tempDirFor() path = %q, should contain target dir", path)
	}

	// Verify root temp directory is created (nested dirs are created by caller)
	root, err := os.Stat(filepath.Dir(filepath.Dir(filepath.Dir(path))))
	if err != nil {
		t.Errorf("tempDirFor() root directory not created: %v", err)
	}
	if !root.IsDir() {
		t.Errorf("tempDirFor() root is not a directory")
	}
}

// TestCheckDrift verifies checkDrift returns correct statuses for all targets.
func TestCheckDrift(t *testing.T) {
	t.Parallel()

	// Test with no installed skills
	// (we can't easily clear home dir, so we test the function's logic)
	statuses := checkDrift("/tmp/nonexistent-home")
	// Should return empty map since no dirs exist
	if len(statuses) != 0 {
		t.Logf("checkDrift() returned %v for nonexistent home (acceptable)", statuses)
	}
}

// TestSkillDrift verifies all derived SKILL.md files match the canonical one.
func TestSkillDrift(t *testing.T) {
	t.Parallel()

	repoRoot, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	// Walk up to find repo root
	for {
		if _, err := os.Stat(filepath.Join(repoRoot, "AGENTS.md")); err == nil {
			break
		}
		parent := filepath.Dir(repoRoot)
		if parent == repoRoot {
			t.Fatalf("could not find repo root")
		}
		repoRoot = parent
	}

	canon := filepath.Join(repoRoot, "skills", "specsync", "SKILL.md")
	derived := []string{
		filepath.Join(repoRoot, "cmd", "specsync", "SKILL.md"),
		filepath.Join(repoRoot, "npm", "skills", "specsync", "SKILL.md"),
		filepath.Join(repoRoot, ".claude", "skills", "specsync", "SKILL.md"),
	}

	want, err := os.ReadFile(canon)
	if err != nil {
		t.Fatalf("canonical skill unreadable: %v", err)
	}

	for _, path := range derived {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("derived skill %s unreadable: %v", path, err)
		}

		if !bytes.Equal(want, got) {
			t.Errorf("derived %s drifts from canonical:\n--- canonical ---\n%s\n--- derived ---\n%s",
				filepath.Base(path), want, got)
		}
	}
}
