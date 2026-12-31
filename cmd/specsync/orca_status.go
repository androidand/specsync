package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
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
func projectWorkspaceStage(out io.Writer, q orcaQuery, cfg specsync.OrcaConfig, action, change string) {
	if change == "" {
		return
	}
	stage := "active"
	if action == "archive" {
		stage = "auto"
	}
	projectOrcaStatus(out, q, cfg, stage)
}
