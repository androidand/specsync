package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/androidand/specsync"
)

// orcaWorktree is the part of `orca worktree list --json` the backfill reads.
type orcaWorktree struct {
	ID              string `json:"id"`
	RepoID          string `json:"repoId"`
	Path            string `json:"path"`
	Branch          string `json:"branch"`
	IsMain          bool   `json:"isMainWorktree"`
	IsArchived      bool   `json:"isArchived"`
	WorkspaceStatus string `json:"workspaceStatus"`
}

func parseOrcaWorktrees(out []byte) ([]orcaWorktree, error) {
	var resp struct {
		OK     bool `json:"ok"`
		Result struct {
			Worktrees []orcaWorktree `json:"worktrees"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("read orca worktree list: %w", err)
	}
	if !resp.OK {
		return nil, fmt.Errorf("orca worktree list was not ok")
	}
	return resp.Result.Worktrees, nil
}

// orcaDefaultStatus is what Orca shows for a workspace that was never given one.
const orcaDefaultStatus = "in-progress"

// statusRow is one workspace with the status it has and the one its change's
// stage maps to.
type statusRow struct {
	ID      string
	Path    string
	Change  string
	Stage   string
	Current string
	Wanted  string
}

func (r statusRow) Differs() bool { return r.Current != r.Wanted }

// workspaceStatusPlan lists the workspaces of one repository that belong to a
// change with a mapped stage. The main checkout and archived workspaces are
// left out. resolve names the change and effective stage a branch belongs to.
func workspaceStatusPlan(ws []orcaWorktree, repoID string, resolve func(w orcaWorktree) (change, stage string), cfg specsync.OrcaConfig) []statusRow {
	var rows []statusRow
	for _, w := range ws {
		if w.RepoID != repoID || w.IsMain || w.IsArchived || w.Branch == "" {
			continue
		}
		change, stage := resolve(w)
		if change == "" {
			continue
		}
		wanted, ok := cfg.StatusFor(stage)
		if !ok {
			continue
		}
		cur := w.WorkspaceStatus
		if cur == "" {
			cur = orcaDefaultStatus
		}
		rows = append(rows, statusRow{ID: w.ID, Path: w.Path, Change: change, Stage: stage, Current: cur, Wanted: wanted})
	}
	return rows
}

// applyWorkspaceStatus prints each workspace that differs and, with apply,
// sets the wanted status. Without apply it writes nothing.
func applyWorkspaceStatus(out io.Writer, q orcaQuery, rows []statusRow, apply bool) (failed int) {
	orca := resolveOrca(q.getenv, q.lookPath, q.goos)
	differ := 0
	for _, r := range rows {
		if !r.Differs() {
			continue
		}
		differ++
		fmt.Fprintf(out, "  %-40s %s → %s  (stage %s)\n", r.Change, r.Current, r.Wanted, r.Stage)
		if !apply || orca == "" {
			continue
		}
		if _, err := q.run(orca, "worktree", "set", "--worktree", "id:"+r.ID, "--workspace-status", r.Wanted); err != nil {
			fmt.Fprintf(out, "    not set (%v)\n", err)
			failed++
		}
	}
	switch {
	case differ == 0:
		fmt.Fprintln(out, "workspace status: every workspace already shows its change's stage")
	case apply:
		fmt.Fprintf(out, "workspace status: set %d of %d workspace(s)\n", differ-failed, differ)
	default:
		fmt.Fprintf(out, "workspace status: %d workspace(s) differ; run again with -apply to set them\n", differ)
	}
	return failed
}

// runWorkspaceStatus lists, or with apply sets, the Orca status of this
// repository's workspaces. all covers every workspace Orca lists for the
// repository; otherwise only the current one.
func runWorkspaceStatus(out io.Writer, q orcaQuery, root string, all, apply bool, cfg specsync.OrcaConfig) error {
	orca := resolveOrca(q.getenv, q.lookPath, q.goos)
	if orca == "" {
		return fmt.Errorf("workspace status: Orca CLI not found")
	}
	cur, err := q.run(orca, "worktree", "current", "--json")
	if err != nil {
		return fmt.Errorf("workspace status: this directory is not an Orca workspace (%v)", err)
	}
	repoID, curPath := parseOrcaCurrent(cur)
	if repoID == "" {
		return fmt.Errorf("workspace status: Orca did not say which repository this workspace belongs to")
	}
	listed, err := q.run(orca, "worktree", "list", "--json")
	if err != nil {
		return fmt.Errorf("workspace status: %v", err)
	}
	ws, err := parseOrcaWorktrees(listed)
	if err != nil {
		return err
	}
	if !all {
		here, _ := os.Getwd()
		ws = onlyPath(ws, here, curPath)
	}
	if !cfg.Project() {
		fmt.Fprintln(out, "workspace status: orca.status is off here; showing what projection would set")
	}
	_, def := specsync.CurrentBranches()
	rows := workspaceStatusPlan(ws, repoID, func(w orcaWorktree) (string, string) {
		wsRoot := workspaceOpenspec(w.Path, root)
		slug := specsync.ChangeForBranch(wsRoot, w.Branch, def)
		if slug == "" {
			return "", ""
		}
		c, err := specsync.LoadChangeBySlug(wsRoot, slug)
		if err != nil {
			return "", ""
		}
		return slug, string(c.Stage)
	}, cfg)
	if n := applyWorkspaceStatus(out, q, rows, apply); n > 0 {
		return fmt.Errorf("workspace status: %d workspace(s) could not be set", n)
	}
	return nil
}

// parseOrcaCurrent reads the repository id and path of `orca worktree current --json`.
func parseOrcaCurrent(out []byte) (repoID, path string) {
	var resp struct {
		OK     bool `json:"ok"`
		Result struct {
			Worktree struct {
				RepoID string `json:"repoId"`
				Path   string `json:"path"`
			} `json:"worktree"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &resp); err != nil || !resp.OK {
		return "", ""
	}
	return resp.Result.Worktree.RepoID, resp.Result.Worktree.Path
}

// onlyPath keeps the workspaces at one of the given directories, comparing
// real paths so a symlinked checkout still matches.
func onlyPath(ws []orcaWorktree, dirs ...string) []orcaWorktree {
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	want := map[string]bool{}
	for _, d := range dirs {
		if d != "" {
			want[real(d)] = true
		}
	}
	var out []orcaWorktree
	for _, w := range ws {
		if want[real(w.Path)] {
			out = append(out, w)
		}
	}
	return out
}

// workspaceOpenspec is the openspec directory of a workspace's own checkout,
// because a change's stage is kept per checkout: a sibling worktree may hold a
// different stage than this one. It falls back to this checkout's when the
// workspace has none.
func workspaceOpenspec(wsPath, fallback string) string {
	if d := filepath.Join(wsPath, "openspec"); isDir(d) {
		return d
	}
	return fallback
}
