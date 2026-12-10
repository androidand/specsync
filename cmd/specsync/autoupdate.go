package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// skillVersionRegex extracts the semantic version from the skill version marker.
// Matches: <!-- specsync-skill-version: X.Y.Z -->
var skillVersionRegex = regexp.MustCompile(`<!--\s*specsync-skill-version:\s*([^\s]+)\s*-->`)

// extractSkillVersion extracts the version string from embedded SKILL.md content.
// Returns empty string if the marker is not found.
func extractSkillVersion(content []byte) string {
	matches := skillVersionRegex.FindSubmatch(content)
	if len(matches) > 1 {
		return string(matches[1])
	}
	return ""
}

// versionCompare returns true if current > installed semantically.
// Simplified: splits on dots, compares numeric segments left-to-right.
// Returns false if either version is unparseable or equal.
func versionCompare(current, installed string) bool {
	if current == "" || installed == "" {
		return false
	}
	if current == installed {
		return false
	}

	currParts := strings.Split(strings.TrimSpace(current), ".")
	instParts := strings.Split(strings.TrimSpace(installed), ".")

	// Compare up to the length of the shorter version
	minLen := len(currParts)
	if len(instParts) < minLen {
		minLen = len(instParts)
	}

	for i := 0; i < minLen; i++ {
		var currNum, instNum int
		_, _ = fmt.Sscanf(currParts[i], "%d", &currNum)
		_, _ = fmt.Sscanf(instParts[i], "%d", &instNum)

		if currNum > instNum {
			return true
		}
		if currNum < instNum {
			return false
		}
	}

	// If all compared parts are equal, current is newer if it has more parts
	return len(currParts) > len(instParts)
}

// staleSkillDirs returns the skill directories under home whose SKILL.md
// the auto-update replaces, and only when binaryVersion is newer than what is
// installed, so an older binary never downgrades a skill:
//   - specsync's own unedited copy (it matches its record) when binaryVersion
//     is newer than the specsync version in the record (or, for a record
//     without one, than the file's version marker);
//   - an unrecorded file whose version marker is older than binaryVersion
//     (how the auto-update treated every file before records existed).
//
// An edited file, a symlinked one, and a directory with no SKILL.md are never
// touched.
func staleSkillDirs(home, binaryVersion string) []string {
	var dirs []string
	for _, t := range skillTargets {
		dir := filepath.Join(append([]string{home}, t.relPath...)...)
		skillFile := filepath.Join(dir, "SKILL.md")
		var installed string
		switch classifySkill(skillFile) {
		case skillOwn:
			_, installed = readSkillRecordFull(skillFile)
			if installed == "" {
				installed = markerVersion(skillFile)
			}
		case skillUnrecorded:
			installed = markerVersion(skillFile)
		default:
			continue
		}
		if installed != "" && versionCompare(binaryVersion, installed) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// markerVersion returns the version marker in the file at path, or "".
func markerVersion(path string) string {
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return extractSkillVersion(content)
}

// updateSkillsIfNeeded replaces every installed skill staleSkillDirs selects
// with the embedded skill and records it. Dev builds never update.
// Returns true if an update was performed. Errors are logged but do not block
// execution.
func updateSkillsIfNeeded(binaryVersion string) bool {
	if binaryVersion == "" || binaryVersion == "dev" {
		return false
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}

	var updated int
	for _, dir := range staleSkillDirs(home, binaryVersion) {
		dest, err := writeSkill(dir)
		if dest == "" {
			fmt.Fprintf(os.Stderr, "specsync: warning: could not auto-update skill in %s (%v)\n", dir, err)
			continue
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "specsync: warning: %s: %v\n", dir, err)
		}
		updated++
	}

	if updated > 0 {
		fmt.Fprintf(os.Stderr, "specsync: auto-updated %d skill file(s) to version %s\n", updated, binaryVersion)
		return true
	}
	return false
}
