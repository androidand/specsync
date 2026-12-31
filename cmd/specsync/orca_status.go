package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/androidand/specsync"
)

// realOrcaQuery runs the real Orca CLI.
func realOrcaQuery() orcaQuery {
	return orcaQuery{
		run: func(name string, args ...string) ([]byte, error) {
			return exec.CommandContext(context.Background(), name, args...).Output()
		},
		lookPath: exec.LookPath,
		getenv:   os.Getenv,
		goos:     runtime.GOOS,
	}
}

// orcaStatusConfig reads the `orca:` section of the repository's config. It
// never fails: a bad config is reported by `doctor config`, and projection
// stays off for anything it cannot read.
func orcaStatusConfig(repoRoot string) specsync.OrcaConfig {
	w, issues := specsync.LoadWays(repoRoot)
	for _, is := range issues {
		if is.Key == "orca.status" {
			return specsync.OrcaConfig{}
		}
	}
	return w.Orca
}

// projectOrcaStatus sets the current Orca workspace's board status to the one
// the config maps the stage to. It does nothing unless `orca.status: project`,
// and it never returns an error: a missing Orca, a directory that is not an
// Orca workspace or a refused call prints one line and leaves the stage as it
// was written.
func projectOrcaStatus(out io.Writer, q orcaQuery, cfg specsync.OrcaConfig, stage string) {
	if !cfg.Project() {
		return
	}
	status, ok := cfg.StatusFor(stage)
	if !ok {
		return
	}
	orca := resolveOrca(q.getenv, q.lookPath, q.goos)
	if orca == "" {
		fmt.Fprintf(out, "orca: Orca CLI not found; status %s not projected\n", status)
		return
	}
	if _, err := q.run(orca, "worktree", "set", "--worktree", "current", "--workspace-status", status); err != nil {
		fmt.Fprintf(out, "orca: workspace status %s not projected (%v)\n", status, err)
		return
	}
	fmt.Fprintf(out, "orca: workspace status → %s\n", status)
}

// projectWorkspaceStage projects what `workspace setup|archive` wrote: setup
// sets the stage active, archive sets it back to auto. An empty change means
// the workspace named none and nothing was written.
func projectWorkspaceStage(out io.Writer, q orcaQuery, cfg specsync.OrcaConfig, action, root, change string) {
	if change == "" {
		return
	}
	stage := "active"
	if action == "archive" {
		stage = "auto"
	}
	projectOrcaStatus(out, q, cfg, effectiveStage(root, change, stage))
}

// effectiveStage turns auto into the stage the change derives from its tasks,
// so a finished change does not show as in progress.
func effectiveStage(root, change, stage string) string {
	if stage != "auto" || root == "" {
		return stage
	}
	if c, err := specsync.LoadChangeBySlug(root, change); err == nil {
		return string(c.Stage)
	}
	return stage
}

// ownsWorkspace reports whether the change is the one this workspace's branch
// names. Orca's `current` selector means this workspace, so only that change
// may move its card.
func ownsWorkspace(root, change string) bool {
	slug, _ := changeFromBranchFn(root)
	return slug != "" && slug == change
}

// repoOfOpenspec is the directory whose openspec/specsync.yml sits beside the
// change data, so config and changes come from the same checkout even with
// -openspec. It falls back to the working directory.
func repoOfOpenspec(root string) string {
	if filepath.Base(root) == "openspec" {
		return filepath.Dir(root)
	}
	return "."
}
