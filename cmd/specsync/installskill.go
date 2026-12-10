package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "embed"
)

//go:embed SKILL.md
var skillContent []byte

// target describes a named agent skill directory.
type target struct {
	flag    string
	label   string
	relPath []string // relative to home dir
	aliases []string // other flags that resolve to this target
}

var skillTargets = []target{
	{
		flag:    "claude-code",
		label:   "Claude Code",
		relPath: []string{".claude", "skills", "specsync"},
	},
	{
		flag:    "agents",
		label:   "Agent Skills",
		relPath: []string{".agents", "skills", "specsync"},
		aliases: []string{"codex", "opencode"},
	},
}

// aliasToFlag maps alias flags to their canonical target flag.
var aliasToFlag = func() map[string]string {
	m := make(map[string]string)
	for _, t := range skillTargets {
		for _, a := range t.aliases {
			m[a] = t.flag
		}
	}
	return m
}()

// driftStatus reports the relationship between installed and canonical content.
type driftStatus string

const (
	driftNone     driftStatus = "none"
	driftOutdated driftStatus = "outdated"
	driftDrifted  driftStatus = "drifted"
)

// checkDrift compares every installed SKILL.md against the canonical source
// and returns a map of target_flag -> drift status string ("none", "outdated",
// "drifted").  A target is skipped (not present in the map) when its
// destination directory does not exist.
func checkDrift(home string) map[string]string {
	result := make(map[string]string)

	for _, t := range skillTargets {
		dest := filepath.Join(append([]string{home}, t.relPath...)...)
		dest = filepath.Join(dest, "SKILL.md")
		status := checkSingleDrift(dest)
		if status == "" {
			continue // directory does not exist
		}
		result[t.flag] = string(status)
	}

	return result
}

// skillRecordName is the file install-skill writes beside SKILL.md to record
// what it installed. Its first line is in `sha256sum` format
// ("<hex>  SKILL.md"); a second line, "# specsync <version>", names the
// specsync version that wrote it, so an auto-update never downgrades a skill
// a newer specsync installed. It is a dotfile, so agent hosts that list a
// skill directory's resources skip it, and it never ends in .md.
const skillRecordName = ".specsync-skill.sha256"

// skillState classifies an installed SKILL.md.
type skillState int

const (
	skillAbsent     skillState = iota // no file
	skillCurrent                      // identical to the embedded skill
	skillOwn                          // matches its record: specsync's unedited older copy
	skillEdited                       // differs from its record: edited after install
	skillUnrecorded                   // differs from the embedded skill and has no record
	skillLinked                       // the skill directory or SKILL.md is a symlink: user-managed
)

func skillHash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func skillRecordPath(skillFile string) string {
	return filepath.Join(filepath.Dir(skillFile), skillRecordName)
}

// readSkillRecordFull returns the hash and the specsync version recorded
// beside skillFile; either is "" when absent.
func readSkillRecordFull(skillFile string) (hash, ver string) {
	b, err := os.ReadFile(skillRecordPath(skillFile))
	if err != nil {
		return "", ""
	}
	for i, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		switch {
		case i == 0 && len(fields) > 0:
			hash = strings.ToLower(fields[0])
		case len(fields) == 3 && fields[0] == "#" && fields[1] == "specsync":
			ver = fields[2]
		}
	}
	return hash, ver
}

// readSkillRecord returns the hash recorded beside skillFile, or "" when there
// is no readable record.
func readSkillRecord(skillFile string) string {
	hash, _ := readSkillRecordFull(skillFile)
	return hash
}

func isSymlink(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

// skillLinkedPath returns the skill directory or SKILL.md when either is a
// symlink, else "".
func skillLinkedPath(skillFile string) string {
	for _, p := range []string{filepath.Dir(skillFile), skillFile} {
		if isSymlink(p) {
			return p
		}
	}
	return ""
}

// classifySkill reports what the file at skillFile is relative to the
// embedded skill and its install record.
func classifySkill(skillFile string) skillState {
	if skillLinkedPath(skillFile) != "" {
		return skillLinked
	}
	content, err := os.ReadFile(skillFile)
	if err != nil {
		return skillAbsent
	}
	if bytes.Equal(content, skillContent) {
		return skillCurrent
	}
	switch rec := readSkillRecord(skillFile); {
	case rec == "":
		return skillUnrecorded
	case rec == skillHash(content):
		return skillOwn
	default:
		return skillEdited
	}
}

// recordError reports that SKILL.md was written but its record was not.
type recordError struct{ err error }

func (e *recordError) Error() string {
	return fmt.Sprintf("wrote SKILL.md but could not record it in %s: %v", skillRecordName, e.err)
}

func (e *recordError) Unwrap() error { return e.err }

// writeFileAtomic writes content to a temp file in path's directory and
// renames it over path, so path is never left half-written. A symlink at
// path is replaced, not written through.
func writeFileAtomic(path string, content []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(content)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(name, 0o644)); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// writeRecordFile writes the install record; tests replace it to simulate a
// failed record write.
var writeRecordFile = writeFileAtomic

// writeSkill writes the embedded skill to dir/SKILL.md and records its hash
// and the specsync version beside it. The old record is removed before
// SKILL.md is replaced, so an interrupted write leaves an unrecorded file
// (kept by install, replaced by a newer auto-update) rather than new text
// under an old record, which would read as edited forever. When only the
// record fails, it returns the path with a *recordError.
func writeSkill(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, "SKILL.md")
	record := skillRecordPath(dest)
	if err := os.Remove(record); err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("remove old %s: %w", skillRecordName, err)
	}
	if err := writeFileAtomic(dest, skillContent); err != nil {
		return "", err
	}
	text := skillHash(skillContent) + "  SKILL.md\n# specsync " + version + "\n"
	if err := writeRecordFile(record, []byte(text)); err != nil {
		return dest, &recordError{err}
	}
	return dest, nil
}

// skillWriteNote is the trailing note for a write that succeeded but could
// not be recorded, or "".
func skillWriteNote(err error) string {
	var re *recordError
	if errors.As(err, &re) {
		return "  (" + re.Error() + ")"
	}
	return ""
}

// checkSingleDrift evaluates a single installed SKILL.md against the canonical
// content and returns the drift status string, or "" when the file does not
// exist. A file that still matches its install record is "outdated"; one that
// differs from its record is "drifted". A file without a record falls back to
// comparing version markers.
func checkSingleDrift(installedPath string) driftStatus {
	switch classifySkill(installedPath) {
	case skillAbsent:
		return ""
	case skillCurrent:
		return driftNone
	case skillLinked:
		content, err := os.ReadFile(installedPath)
		if err != nil {
			return ""
		}
		if bytes.Equal(content, skillContent) {
			return driftNone
		}
		return driftDrifted
	case skillOwn:
		return driftOutdated
	case skillEdited:
		return driftDrifted
	}

	installedContent, err := os.ReadFile(installedPath)
	if err != nil {
		return ""
	}
	installedVer := extractSkillVersion(installedContent)
	canonicalVer := extractSkillVersion(skillContent)
	if installedVer != "" && canonicalVer != "" && versionCompare(canonicalVer, installedVer) {
		return driftOutdated
	}
	return driftDrifted
}

// tempDirFor creates a temporary top-level directory under the system temp
// directory and returns the skill directory inside it (mirroring the target's
// relPath).  The caller is responsible for cleaning up the temp root.
func tempDirFor(target target) (string, func(), error) {
	root, err := os.MkdirTemp("", "specskill-*")
	if err != nil {
		return "", nil, fmt.Errorf("create temp root: %w", err)
	}
	cleanup := func() { os.RemoveAll(root) }
	skillPath := filepath.Join(append([]string{root}, target.relPath...)...)
	return skillPath, cleanup, nil
}

// tempRootOf returns the temp root that tempDirFor created for skillDir.
func tempRootOf(skillDir string, t target) string {
	root := skillDir
	for range t.relPath {
		root = filepath.Dir(root)
	}
	return root
}

// runInstallSkill installs or manages the SpecSync skill file for one or more
// agent harnesses.
//
// Flags
//
//	--all            install to every known agent directory
//	--claude-code    install to Claude Code (~/.claude/skills/specsync)
//	--agents         install to Agent Skills (~/.agents/skills/specsync)
//	--codex          alias for --agents
//	--opencode       alias for --agents
//	--drift          report drift for every known agent directory (no install)
//	--temp           install to a temporary directory for testing (isolated)
//	--rollback       restore canonical content to all selected targets,
//	                 overwriting local edits
//
// Every write also records the file's sha256 in skillRecordName beside it.
// A later install replaces a file that still matches that record (specsync's
// own older copy) and keeps one that differs from it or has no record.
//
// installSkillCmd installs and manages the embedded skill.
type installSkillCmd struct {
	all      *bool
	flags    map[string]*bool
	drift    *bool
	temp     *bool
	rollback *bool
}

func init() { Register(&installSkillCmd{}) }

func (*installSkillCmd) Spec() Spec {
	return Spec{
		Name:     "install-skill",
		Group:    GroupHousekeeping,
		Summary:  "Install the specsync skill for your coding agent.",
		Mutates:  true,
		Workflow: AgentCommandWorkflow{Position: "setup"},
		Safety: []string{
			"Writes SKILL.md and a .specsync-skill.sha256 record of it under the agent's skills directory in your home directory",
			"Replaces an installed SKILL.md only when it still matches that record; an edited, unrecorded or symlinked one is kept (-rollback replaces it)",
		},
		Examples: []string{
			"specsync install-skill -claude-code",
			"specsync install-skill -all",
			"specsync install-skill -drift",
		},
	}
}

func (cm *installSkillCmd) Flags(fs *flag.FlagSet) {
	cm.all = fs.Bool("all", false, "install to every known agent directory")
	cm.flags = make(map[string]*bool)
	for _, t := range skillTargets {
		cm.flags[t.flag] = fs.Bool(t.flag, false, fmt.Sprintf("install to %s (~/%s)", t.label, filepath.Join(t.relPath...)))
		for _, a := range t.aliases {
			cm.flags[a] = fs.Bool(a, false, fmt.Sprintf("alias for -%s", t.flag))
		}
	}
	cm.drift = fs.Bool("drift", false, "report each installed skill as none, outdated (unedited older copy) or drifted (edited) (no install)")
	cm.temp = fs.Bool("temp", false, "install to a temporary directory for testing (isolated)")
	cm.rollback = fs.Bool("rollback", false, "restore canonical content to all selected targets, overwriting local edits")
}

func (cm *installSkillCmd) Run(_ context.Context, args []string) error {
	fs := flagSetFor(cm)
	_ = fs.Parse(args)
	checkArgs(fs, args, 0)
	cm.run()
	return nil
}

func (cm *installSkillCmd) run() {
	all, flags, drift, temp, rollback := cm.all, cm.flags, cm.drift, cm.temp, cm.rollback

	home, err := os.UserHomeDir()
	if err != nil {
		fail(fmt.Errorf("install-skill: cannot determine home directory: %w", err))
	}

	// --drift: report drift and exit.
	if *drift {
		statuses := checkDrift(home)
		if len(statuses) == 0 {
			fmt.Println("No installed skill files found.")
			return
		}

		// Print a header.
		fmt.Printf("%-15s %-10s\n", "TARGET", "STATUS")
		fmt.Println(strings.Repeat("-", 30))

		for _, t := range skillTargets {
			status, ok := statuses[t.flag]
			if !ok {
				fmt.Printf("%-15s (not installed)\n", t.label)
				continue
			}
			fmt.Printf("%-15s %s\n", t.label, status)
		}
		return
	}

	// Resolve selected targets, deduplicating aliases.
	selected := make(map[string]bool)
	for _, t := range skillTargets {
		if *all {
			selected[t.flag] = true
			continue
		}
		if *flags[t.flag] {
			selected[t.flag] = true
			continue
		}
		for _, a := range t.aliases {
			if *flags[a] {
				selected[t.flag] = true
			}
		}
	}

	// --rollback: restore canonical content to all selected targets,
	// overwriting local overrides.
	if *rollback {
		if !selected["claude-code"] && !selected["agents"] {
			fmt.Fprintln(os.Stderr, "specsync install-skill --rollback: specify --all or at least one platform flag")
			fmt.Fprintln(os.Stderr, "  --all            rollback every known agent directory")
			fmt.Fprintln(os.Stderr, "  --claude-code    rollback Claude Code")
			fmt.Fprintln(os.Stderr, "  --agents         rollback Agent Skills")
			fmt.Fprintln(os.Stderr, "  --codex          alias for --agents")
			fmt.Fprintln(os.Stderr, "  --opencode       alias for --agents")
			os.Exit(1)
		}

		fmt.Fprintln(os.Stderr, "Rolling back SpecSync skill to canonical revision...")

		canonicalVer := extractSkillVersion(skillContent)

		for _, t := range skillTargets {
			if !selected[t.flag] {
				continue
			}
			dir := filepath.Join(append([]string{home}, t.relPath...)...)

			// Write canonical content (overriding any local changes). A
			// symlinked SKILL.md is replaced by a regular file; a symlinked
			// directory is written through.
			var linkNote string
			switch linked := skillLinkedPath(filepath.Join(dir, "SKILL.md")); {
			case linked == dir:
				linkNote = "  (written through the symlinked directory)"
			case linked != "":
				linkNote = "  (replaced the symlink with a regular file)"
			}
			dest, err := writeSkill(dir)
			if dest == "" {
				fmt.Printf("  skipped  %-20s (%s)\n", t.label, err)
				continue
			}

			fmt.Printf("  rolled   %-20s %s%s%s\n", t.label, dest, linkNote, skillWriteNote(err))
		}

		if canonicalVer != "" && canonicalVer != "dev" {
			fmt.Printf("\nRolled back to specsync skill version %s\n", canonicalVer)
		}
		return
	}

	// --temp: install to a temporary directory for testing.
	if *temp {
		if !selected["claude-code"] && !selected["agents"] {
			fmt.Fprintln(os.Stderr, "specsync install-skill --temp: specify --all or at least one platform flag")
			fmt.Fprintln(os.Stderr, "  --all            install to temp dirs for every platform")
			fmt.Fprintln(os.Stderr, "  --claude-code    install to temp dir for Claude Code")
			fmt.Fprintln(os.Stderr, "  --agents         install to temp dir for Agent Skills")
			fmt.Fprintln(os.Stderr, "  --codex          alias for --agents")
			fmt.Fprintln(os.Stderr, "  --opencode       alias for --agents")
			os.Exit(1)
		}

		fmt.Fprintln(os.Stderr, "Installing SpecSync skill to temporary directory...")

		canonicalVer := extractSkillVersion(skillContent)

		for _, t := range skillTargets {
			if !selected[t.flag] {
				continue
			}

			skillDir, cleanup, err := tempDirFor(t)
			if err != nil {
				fmt.Printf("  skipped  %-20s (%s)\n", t.label, err)
				continue
			}

			skillPath, err := writeSkill(skillDir)
			if skillPath == "" {
				cleanup()
				fmt.Printf("  skipped  %-20s (%s)\n", t.label, err)
				continue
			}

			fmt.Printf("  wrote    %-20s %s%s\n", t.label, skillPath, skillWriteNote(err))
			fmt.Printf("             temp root: %s (not cleaned up)\n", tempRootOf(skillDir, t))

			// Store the cleanup function so we can report it;
			// we do NOT call cleanup here — the temp dir must persist
			// for the user to inspect.
			_ = cleanup
		}

		if canonicalVer != "" && canonicalVer != "dev" {
			fmt.Printf("\nInstalled specsync skill version %s (temp)\n", canonicalVer)
		}
		return
	}

	// Normal install path: replace specsync's own copies, keep edited ones.
	installedVersion := extractSkillVersion(skillContent)

	fmt.Fprintln(os.Stderr, "Installing SpecSync skill...")

	for _, t := range skillTargets {
		if !selected[t.flag] {
			continue
		}
		dir := filepath.Join(append([]string{home}, t.relPath...)...)

		switch classifySkill(filepath.Join(dir, "SKILL.md")) {
		case skillEdited:
			fmt.Printf("  skipped  %-20s (edited since install; -rollback replaces it)\n", t.label)
			continue
		case skillUnrecorded:
			fmt.Printf("  skipped  %-20s (local override preserved; -rollback replaces it)\n", t.label)
			continue
		case skillLinked:
			fmt.Printf("  skipped  %-20s (symlink, managed outside specsync; -rollback replaces it)\n", t.label)
			continue
		}

		dest, err := writeSkill(dir)
		if dest == "" {
			fmt.Printf("  skipped  %-20s (%s)\n", t.label, err)
			continue
		}

		var extra string
		if t.label == "Agent Skills" {
			extra = "  Used by: Codex, OpenCode, and other Agent Skills hosts"
		}

		fmt.Printf("  wrote    %-20s %s%s\n", t.label, dest, skillWriteNote(err))
		if extra != "" {
			fmt.Printf("             %s\n", extra)
		}
	}

	if installedVersion != "" && installedVersion != "dev" {
		fmt.Printf("\nInstalled specsync skill version %s\n", installedVersion)
	}
}
