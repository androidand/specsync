package specsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// A slow Orca may well manage the worktree, unlike one that is closed.
var errOrcaTimeout = errors.New("Orca did not answer in time, so it may manage this workspace; the worktree and branch were left in place")

// orcaShowTimeout bounds the question whether Orca manages a worktree.
var orcaShowTimeout = 15 * time.Second

// orcaWorkspace returns Orca's id for the row's worktree, or "" when Orca does
// not manage it. answered is false when there is an Orca to ask and it did not
// say either way. The error is errOrcaTimeout when it did not answer in time.
func (o CleanupOptions) orcaWorkspace(ctx context.Context, row ChangeTopology) (id string, answered bool, err error) {
	if o.Orca == "" {
		return "", true, nil
	}
	ctx, cancel := context.WithTimeout(ctx, orcaShowTimeout)
	defer cancel()
	out, _ := runOrcaFn(ctx, row.Store, []string{o.Orca, "worktree", "show", "--worktree", "path:" + row.Worktree, "--json"})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", false, errOrcaTimeout
	}
	var reply struct {
		OK     bool `json:"ok"`
		Result struct {
			Worktree struct {
				ID string `json:"id"`
			} `json:"worktree"`
		} `json:"result"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	// Warnings may precede the JSON; a reply without any is no answer.
	start := strings.IndexByte(out, '{')
	if start < 0 || json.NewDecoder(strings.NewReader(out[start:])).Decode(&reply) != nil {
		return "", false, nil
	}
	if reply.OK {
		id = reply.Result.Worktree.ID
	}
	return id, id != "" || reply.Error.Code == "selector_not_found", nil
}

// removeWorktree removes a candidate's worktree and says how. An Orca
// workspace is removed by Orca, without --force, and a refusal is final:
// removing it with git would leave its terminals running in a missing folder.
func (o CleanupOptions) removeWorktree(ctx context.Context, row ChangeTopology) (string, error) {
	id, answered, err := o.orcaWorkspace(ctx, row)
	if err != nil {
		return "", err
	}
	if id != "" {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		out, err := runOrcaFn(ctx, row.Store, []string{o.Orca, "worktree", "rm", "--worktree", "id:" + id, "--json"})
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
