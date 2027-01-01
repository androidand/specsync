package specsync

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// orcaWorkspace reports whether Orca manages the row's worktree. answered is
// false when there is an Orca to ask and it did not say either way.
func (o CleanupOptions) orcaWorkspace(ctx context.Context, row ChangeTopology) (managed, answered bool) {
	if o.Orca == "" {
		return false, true
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, _ := runOrcaFn(ctx, row.Store, []string{o.Orca, "worktree", "show", "--worktree", "path:" + row.Worktree, "--json"})
	var reply struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	// Warnings may precede the JSON; a reply without any is no answer.
	start := strings.IndexByte(out, '{')
	if start < 0 || json.NewDecoder(strings.NewReader(out[start:])).Decode(&reply) != nil {
		return false, false
	}
	return reply.OK, reply.OK || reply.Error.Code == "selector_not_found"
}

// removeWorktree removes a candidate's worktree and says how. An Orca
// workspace is removed by Orca, without --force, and a refusal is final:
// removing it with git would leave its terminals running in a missing folder.
func (o CleanupOptions) removeWorktree(ctx context.Context, row ChangeTopology) (string, error) {
	managed, answered := o.orcaWorkspace(ctx, row)
	if managed {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		out, err := runOrcaFn(ctx, row.Store, []string{o.Orca, "worktree", "rm", "--worktree", "path:" + row.Worktree, "--json"})
		if err != nil {
			return "", fmt.Errorf("Orca did not remove the workspace: %s (%w); the worktree and branch were left in place", SanitizeText(out, 300), err)
		}
		return "removed worktree " + row.Worktree + " through Orca", nil
	}
	if _, err := gitIn(ctx, row.Store, "worktree", "remove", row.Worktree); err != nil {
		return "", err
	}
	done := "removed worktree " + row.Worktree
	if !answered {
		done += " with git (Orca did not answer)"
	}
	return done, nil
}
