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
// the auto-update replaces: specsync's own unedited older copy (it still
// matches its install record), or an unrecorded file whose version marker is
// older than binaryVersion (how the auto-update treated every file before
// records existed). An edited file, one that differs from its record, is
// never replaced, and a directory with no SKILL.md is never created.
func staleSkillDirs(home, binaryVersion string) []string {
	var dirs []string
	for _, t := range skillTargets {
		dir := filepath.Join(append([]string{home}, t.relPath...)...)
		skillFile := filepath.Join(dir, "SKILL.md")
		switch classifySkill(skillFile) {
		case skillOwn:
			dirs = append(dirs, dir)
		case skillUnrecorded:
			content, err := os.ReadFile(skillFile)
			if err != nil {
				continue
			}
			if installed := extractSkillVersion(content); installed != "" && versionCompare(binaryVersion, installed) {
				dirs = append(dirs, dir)
			}
		}
	}
	return dirs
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
		if _, err := writeSkill(dir); err != nil {
			fmt.Fprintf(os.Stderr, "specsync: warning: could not auto-update skill in %s (%v)\n", dir, err)
			continue
		}
		updated++
	}

	if updated > 0 {
		fmt.Fprintf(os.Stderr, "specsync: auto-updated %d skill file(s) to version %s\n", updated, binaryVersion)
		return true
	}
	return false
}
