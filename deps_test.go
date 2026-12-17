package specsync

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestReadDependencies verifies that ReadDependencies parses the GraphQL
// response into DependencyEdge values.
func TestReadDependencies(t *testing.T) {
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			return `{
				"data": {
					"repository": {
						"issue": {
							"blockedBy": {
								"edges": [
									{
										"node": {
											"id": "I_kwDOA123",
											"databaseId": 5,
											"url": "https://github.com/owner/repo/issues/5"
										}
									}
								]
							},
							"blocking": {
								"edges": [
									{
										"node": {
											"id": "I_kwDOA456",
											"databaseId": 10,
											"url": "https://github.com/owner/repo/issues/10"
										}
									}
								]
							}
						}
					}
				}
			}`, nil
		}
		return "", nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	edges, err := prov.ReadDependencies(context.Background(), Ref{
		Provider: "github:owner/repo",
		ID:       "42",
		URL:      "https://github.com/owner/repo/issues/42",
	})
	if err != nil {
		t.Fatalf("ReadDependencies: %v", err)
	}

	if len(edges) != 2 {
		t.Fatalf("expected 2 edges, got %d", len(edges))
	}

	// BlockedBy edge.
	if edges[0].Ref.ID != "5" {
		t.Errorf("blockedBy edge ID = %q, want 5", edges[0].Ref.ID)
	}
	if edges[0].NodeID != "I_kwDOA123" {
		t.Errorf("blockedBy edge NodeID = %q, want I_kwDOA123", edges[0].NodeID)
	}
	if edges[0].IsBlocks {
		t.Error("blockedBy edge should not have IsBlocks set")
	}

	// Blocking edge (IsBlocks).
	if edges[1].Ref.ID != "10" {
		t.Errorf("blocking edge ID = %q, want 10", edges[1].Ref.ID)
	}
	if !edges[1].IsBlocks {
		t.Error("blocking edge should have IsBlocks set")
	}
}

// TestReadDependencies_Empty verifies that an issue with no dependencies
// returns an empty list.
func TestReadDependencies_Empty(t *testing.T) {
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			return `{
				"data": {
					"repository": {
						"issue": {
							"blockedBy": {"edges": []},
							"blocking": {"edges": []}
						}
					}
				}
			}`, nil
		}
		return "", nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	edges, err := prov.ReadDependencies(context.Background(), Ref{
		Provider: "github:owner/repo",
		ID:       "42",
		URL:      "https://github.com/owner/repo/issues/42",
	})
	if err != nil {
		t.Fatalf("ReadDependencies: %v", err)
	}

	if len(edges) != 0 {
		t.Errorf("expected 0 edges, got %d", len(edges))
	}
}

// TestResolveNodeID verifies that ResolveNodeID parses the GraphQL response.
func TestResolveNodeID(t *testing.T) {
	fake := func(ctx context.Context, args ...string) (string, error) {
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	nodeID, err := prov.ResolveNodeID(context.Background(), "https://github.com/owner/repo/issues/42")
	if err != nil {
		t.Fatalf("ResolveNodeID: %v", err)
	}
	if nodeID != "I_kwDOA999" {
		t.Errorf("ResolveNodeID = %q, want I_kwDOA999", nodeID)
	}
}

// ghVar returns the value of the gh field flag (-f/-F name=value) for name.
func ghVar(args []string, name string) (string, bool) {
	for i := 0; i+1 < len(args); i++ {
		if (args[i] == "-f" || args[i] == "-F") && strings.HasPrefix(args[i+1], name+"=") {
			return strings.TrimPrefix(args[i+1], name+"="), true
		}
	}
	return "", false
}

// TestBlockedByMutationInput pins the AddBlockedByInput / RemoveBlockedByInput
// field names GitHub accepts: issueId and blockingIssueId (blockedById is
// rejected), both GraphQL node ids.
func TestBlockedByMutationInput(t *testing.T) {
	for _, tc := range []struct {
		op   string
		call func(*GitHubProvider) error
	}{
		{"addBlockedBy", func(p *GitHubProvider) error {
			return p.AddBlockedBy(context.Background(), "I_issue", "I_blocker")
		}},
		{"removeBlockedBy", func(p *GitHubProvider) error {
			return p.RemoveBlockedBy(context.Background(), "I_issue", "I_blocker")
		}},
	} {
		t.Run(tc.op, func(t *testing.T) {
			var args []string
			prov := NewGitHubProviderFuncWithRepo("owner/repo", func(_ context.Context, a ...string) (string, error) {
				args = a
				return `{"data":{"` + tc.op + `":{"clientMutationId":""}}}`, nil
			})
			if err := tc.call(prov); err != nil {
				t.Fatalf("%s: %v", tc.op, err)
			}
			query, _ := ghVar(args, "query")
			want := tc.op + "(input: {issueId: $issueId, blockingIssueId: $blockingIssueId})"
			if !strings.Contains(query, want) {
				t.Errorf("mutation = %q, want it to contain %q", query, want)
			}
			if strings.Contains(query, "blockedById") {
				t.Errorf("mutation still uses blockedById: %q", query)
			}
			if v, _ := ghVar(args, "issueId"); v != "I_issue" {
				t.Errorf("issueId = %q, want I_issue", v)
			}
			if v, _ := ghVar(args, "blockingIssueId"); v != "I_blocker" {
				t.Errorf("blockingIssueId = %q, want I_blocker", v)
			}
		})
	}
}

// TestReadDependenciesQueriesIssueConnections pins the read to the Issue
// blockedBy/blocking connections: issueDependenciesSummary's fields of the
// same names are counts and cannot be expanded into edges.
func TestReadDependenciesQueriesIssueConnections(t *testing.T) {
	var query string
	prov := NewGitHubProviderFuncWithRepo("owner/repo", func(_ context.Context, a ...string) (string, error) {
		query, _ = ghVar(a, "query")
		return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[]},"blocking":{"edges":[]}}}}}`, nil
	})
	if _, err := prov.ReadDependencies(context.Background(), Ref{URL: "https://github.com/owner/repo/issues/42"}); err != nil {
		t.Fatalf("ReadDependencies: %v", err)
	}
	if strings.Contains(query, "issueDependenciesSummary") {
		t.Errorf("query reads issueDependenciesSummary, whose blockedBy/blocking are counts: %q", query)
	}
}

// TestDepKey verifies the stable key generation for refs.
func TestDepKey(t *testing.T) {
	tests := []struct {
		ref  Ref
		want string
	}{
		{
			ref:  Ref{Provider: "github:owner/repo", ID: "42", URL: "https://github.com/owner/repo/issues/42"},
			want: "owner/repo:42",
		},
		{
			ref:  Ref{Provider: "beads:board", ID: "abc123", URL: "https://beads.example/abc123"},
			want: "https://beads.example/abc123",
		},
	}

	for _, tt := range tests {
		got := depKey(tt.ref)
		if got != tt.want {
			t.Errorf("depKey(%v) = %q, want %q", tt.ref, got, tt.want)
		}
	}
}

// TestLoadSaveDepBaseline verifies the baseline cache round-trip.
func TestLoadSaveDepBaseline(t *testing.T) {
	dir := t.TempDir()
	provider := "github:owner/repo"

	// Load from non-existent file returns nil.
	bl, err := loadDepBaseline(dir, provider)
	if err != nil {
		t.Fatalf("loadDepBaseline (non-existent): %v", err)
	}
	if bl != nil {
		t.Error("expected nil baseline for missing file")
	}

	// Save a baseline.
	bl = &DependencyBaseline{
		BlockedBy: map[string]string{
			"owner/repo:5": "I_kwDOA123",
		},
		Blocks: map[string]string{
			"owner/repo:10": "I_kwDOA456",
		},
	}
	if err := saveDepBaseline(dir, provider, bl); err != nil {
		t.Fatalf("saveDepBaseline: %v", err)
	}

	// Load it back.
	loaded, err := loadDepBaseline(dir, provider)
	if err != nil {
		t.Fatalf("loadDepBaseline (existing): %v", err)
	}
	if len(loaded.BlockedBy) != 1 {
		t.Errorf("expected 1 blocked-by entry, got %d", len(loaded.BlockedBy))
	}
	if loaded.BlockedBy["owner/repo:5"] != "I_kwDOA123" {
		t.Errorf("blockedBy key = %q, want I_kwDOA123", loaded.BlockedBy["owner/repo:5"])
	}
	if len(loaded.Blocks) != 1 {
		t.Errorf("expected 1 blocks entry, got %d", len(loaded.Blocks))
	}
}

// TestDepSync_NoOp verifies that DepSync returns empty result when there's
// no GitHub provider (stdlib check).
func TestDepSync_NoOp(t *testing.T) {
	result, err := DepSync(context.Background(), DepSyncOptions{
		Ref: Ref{Provider: "beads:board", ID: "abc123"},
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if len(result.Added) != 0 || len(result.Removed) != 0 {
		t.Error("expected no-op for non-GitHub provider")
	}
}

// TestDepSync_AddBlockedBy verifies that DepSync adds edges that exist
// locally but not on GitHub.
func TestDepSync_AddBlockedBy(t *testing.T) {
	dir := t.TempDir()
	calledAdd := false
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			// No existing dependencies.
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[]},"blocking":{"edges":[]}}}}}`, nil
		}
		if strings.Contains(strings.Join(args, " "), "addBlockedBy") {
			calledAdd = true
			return `{"data":{"addBlockedBy":{"clientMutationId":""}}}`, nil
		}
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  prov,
		Ref: Ref{
			Provider: "github:owner/repo",
			ID:       "42",
			URL:      "https://github.com/owner/repo/issues/42",
		},
		BlockedBy: []Ref{
			{
				Provider: "github:owner/repo",
				ID:       "5",
				URL:      "https://github.com/owner/repo/issues/5",
			},
		},
		Blocks: nil,
		DryRun: false,
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if !calledAdd {
		t.Error("expected addBlockedBy to be called")
	}
	if len(result.Added) != 1 {
		t.Errorf("expected 1 added, got %d", len(result.Added))
	}
}

// TestDepSync_AddBlocks verifies that DepSync adds inverse edges for Blocks.
func TestDepSync_AddBlocks(t *testing.T) {
	dir := t.TempDir()
	calledAdd := false
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			// No existing dependencies.
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[]},"blocking":{"edges":[]}}}}}`, nil
		}
		if strings.Contains(strings.Join(args, " "), "addBlockedBy") {
			calledAdd = true
			return `{"data":{"addBlockedBy":{"clientMutationId":""}}}`, nil
		}
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  prov,
		Ref: Ref{
			Provider: "github:owner/repo",
			ID:       "42",
			URL:      "https://github.com/owner/repo/issues/42",
		},
		BlockedBy: nil,
		Blocks: []Ref{
			{
				Provider: "github:owner/repo",
				ID:       "10",
				URL:      "https://github.com/owner/repo/issues/10",
			},
		},
		DryRun: false,
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if !calledAdd {
		t.Error("expected addBlockedBy to be called for inverse edge")
	}
	if len(result.Added) != 1 {
		t.Errorf("expected 1 added, got %d", len(result.Added))
	}
}

// TestDepSync_RemoveOnRemoval verifies that DepSync removes edges from GitHub
// when they are removed locally and were in the baseline.
func TestDepSync_RemoveOnRemoval(t *testing.T) {
	dir := t.TempDir()
	calledRemove := false
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			// The edge still exists on GitHub.
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[{"node":{"id":"I_kwDOA123","databaseId":5,"url":"https://github.com/owner/repo/issues/5"}}]},"blocking":{"edges":[]}}}}}`, nil
		}
		if strings.Contains(strings.Join(args, " "), "removeBlockedBy") {
			calledRemove = true
			return `{"data":{"removeBlockedBy":{"clientMutationId":""}}}`, nil
		}
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	// Save a baseline with the edge present.
	if err := saveDepBaseline(dir, "github:owner/repo", &DependencyBaseline{
		BlockedBy: map[string]string{
			"owner/repo:5": "I_kwDOA123",
		},
		Blocks: map[string]string{},
	}); err != nil {
		t.Fatalf("saveDepBaseline: %v", err)
	}

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  prov,
		Ref: Ref{
			Provider: "github:owner/repo",
			ID:       "42",
			URL:      "https://github.com/owner/repo/issues/42",
		},
		BlockedBy: nil, // Removed locally.
		Blocks:    nil,
		DryRun:    false,
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if !calledRemove {
		t.Error("expected removeBlockedBy to be called")
	}
	if len(result.Removed) != 1 {
		t.Errorf("expected 1 removed, got %d", len(result.Removed))
	}
}

// TestDepSync_DryRun verifies that DryRun prevents mutations.
func TestDepSync_DryRun(t *testing.T) {
	dir := t.TempDir()
	calledAdd := false
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[]},"blocking":{"edges":[]}}}}}`, nil
		}
		if strings.Contains(strings.Join(args, " "), "addBlockedBy") {
			calledAdd = true
			return `{"data":{"addBlockedBy":{"clientMutationId":""}}}`, nil
		}
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  prov,
		Ref: Ref{
			Provider: "github:owner/repo",
			ID:       "42",
			URL:      "https://github.com/owner/repo/issues/42",
		},
		BlockedBy: []Ref{
			{
				Provider: "github:owner/repo",
				ID:       "5",
				URL:      "https://github.com/owner/repo/issues/5",
			},
		},
		Blocks: nil,
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if calledAdd {
		t.Error("expected no mutations in dry run")
	}
	if len(result.Added) != 1 {
		t.Errorf("expected 1 added, got %d", len(result.Added))
	}
}

// TestDepSync_CrossRepo verifies that DepSync can handle cross-repo
// dependencies.
func TestDepSync_CrossRepo(t *testing.T) {
	dir := t.TempDir()
	calledAdd := false
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[]},"blocking":{"edges":[]}}}}}`, nil
		}
		if strings.Contains(strings.Join(args, " "), "addBlockedBy") {
			calledAdd = true
			return `{"data":{"addBlockedBy":{"clientMutationId":""}}}`, nil
		}
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  prov,
		Ref: Ref{
			Provider: "github:owner/repo",
			ID:       "42",
			URL:      "https://github.com/owner/repo/issues/42",
		},
		BlockedBy: []Ref{
			{
				Provider: "github:other-org/other-repo",
				ID:       "7",
				URL:      "https://github.com/other-org/other-repo/issues/7",
			},
		},
		Blocks: nil,
		DryRun: false,
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if !calledAdd {
		t.Error("expected addBlockedBy to be called for cross-repo dependency")
	}
	if len(result.Added) != 1 {
		t.Errorf("expected 1 added, got %d", len(result.Added))
	}
}

// TestDepSync_UnmanagedEdgeGap verifies that DepSync doesn't remove edges
// that are present on GitHub but not in the local links.md file.
func TestDepSync_UnmanagedEdgeGap(t *testing.T) {
	dir := t.TempDir()
	calledRemove := false
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[{"node":{"id":"I_kwDOA123","databaseId":5,"url":"https://github.com/owner/repo/issues/5"}}]},"blocking":{"edges":[]}}}}}`, nil
		}
		if strings.Contains(strings.Join(args, " "), "removeBlockedBy") {
			calledRemove = true
			return `{"data":{"removeBlockedBy":{"clientMutationId":""}}}`, nil
		}
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  prov,
		Ref: Ref{
			Provider: "github:owner/repo",
			ID:       "42",
			URL:      "https://github.com/owner/repo/issues/42",
		},
		BlockedBy: nil,
		Blocks:    nil,
		DryRun:    false,
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if calledRemove {
		t.Error("expected no removeBlockedBy call for unmanaged edge")
	}
	if len(result.Removed) != 0 {
		t.Errorf("expected 0 removed, got %d", len(result.Removed))
	}
}

// TestDepSync_PullInRemote verifies that a dependency edge present on GitHub
// but not in the local links.md and not in the baseline is pulled into
// result.PulledIn.
func TestDepSync_PullInRemote(t *testing.T) {
	dir := t.TempDir()
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[{"node":{"id":"I_kwDOA123","databaseId":99,"url":"https://github.com/owner/repo/issues/99"}}]},"blocking":{"edges":[]}}}}}`, nil
		}
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  prov,
		Ref: Ref{
			Provider: "github:owner/repo",
			ID:       "42",
			URL:      "https://github.com/owner/repo/issues/42",
		},
		BlockedBy: nil,
		Blocks:    nil,
		DryRun:    false,
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if len(result.PulledIn) != 1 {
		t.Errorf("expected 1 pulled-in edge, got %d: %v", len(result.PulledIn), result.PulledIn)
	}
	if len(result.Added) != 0 {
		t.Errorf("expected 0 added, got %d", len(result.Added))
	}
	if len(result.Removed) != 0 {
		t.Errorf("expected 0 removed, got %d", len(result.Removed))
	}
}

// TestDepSync_CycleErrorSurfaced verifies that DepSync surfaces cycle
// errors from GitHub.
func TestDepSync_CycleErrorSurfaced(t *testing.T) {
	dir := t.TempDir()
	fake := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "blockedBy(first:") {
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[]},"blocking":{"edges":[]}}}}}`, nil
		}
		if strings.Contains(strings.Join(args, " "), "addBlockedBy") {
			return `{"errors":[{"type":"INVALID_FIELD","path":["addBlockedBy"],"message":"Dependency cycle detected"}]}`, nil
		}
		return `{"data":{"repository":{"issue":{"id":"I_kwDOA999"}}}}`, nil
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  prov,
		Ref: Ref{
			Provider: "github:owner/repo",
			ID:       "42",
			URL:      "https://github.com/owner/repo/issues/42",
		},
		BlockedBy: []Ref{
			{
				Provider: "github:owner/repo",
				ID:       "5",
				URL:      "https://github.com/owner/repo/issues/5",
			},
		},
		Blocks: nil,
		DryRun: false,
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if len(result.Errors) == 0 {
		t.Error("expected cycle error to be in result.Errors")
	}
	foundCycle := false
	for _, e := range result.Errors {
		if strings.Contains(e.Error(), "Dependency cycle detected") {
			foundCycle = true
			break
		}
	}
	if !foundCycle {
		t.Errorf("expected cycle error in result.Errors, got: %v", result.Errors)
	}
}

// TestDepSync_MutationsUseNodeIDs verifies that DepSync sends GraphQL node ids
// for both ends of every edge, never the issue number, and that the inverse
// edge for "## Blocks" is set on the target with this issue as the blocker.
func TestDepSync_MutationsUseNodeIDs(t *testing.T) {
	type call struct{ op, issue, blocking string }
	var calls []call
	fake := func(_ context.Context, args ...string) (string, error) {
		query, _ := ghVar(args, "query")
		number, _ := ghVar(args, "number")
		switch {
		case strings.Contains(query, "blockedBy(first:"):
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[]},"blocking":{"edges":[]}}}}}`, nil
		case strings.Contains(query, "addBlockedBy"):
			issue, _ := ghVar(args, "issueId")
			blocking, _ := ghVar(args, "blockingIssueId")
			calls = append(calls, call{"add", issue, blocking})
			return `{"data":{"addBlockedBy":{"clientMutationId":""}}}`, nil
		default:
			return `{"data":{"repository":{"issue":{"id":"I_` + number + `"}}}}`, nil
		}
	}
	prov := NewGitHubProviderFuncWithRepo("owner/repo", fake)

	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: t.TempDir(),
		Provider:  prov,
		Ref:       Ref{Provider: "github:owner/repo", ID: "42", URL: "https://github.com/owner/repo/issues/42"},
		BlockedBy: []Ref{{Provider: "github:owner/repo", ID: "5", URL: "https://github.com/owner/repo/issues/5"}},
		Blocks:    []Ref{{Provider: "github:owner/repo", ID: "10", URL: "https://github.com/owner/repo/issues/10"}},
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	want := []call{{"add", "I_42", "I_5"}, {"add", "I_10", "I_42"}}
	if len(calls) != len(want) {
		t.Fatalf("calls = %+v, want %+v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("call %d = %+v, want %+v", i, calls[i], want[i])
		}
	}
}

// TestDepSync_BlockingEdgeIsNotBlockedBy verifies that an edge where this
// issue blocks another is not read as this issue being blocked by it.
func TestDepSync_BlockingEdgeIsNotBlockedBy(t *testing.T) {
	removed := false
	fake := func(_ context.Context, args ...string) (string, error) {
		query, _ := ghVar(args, "query")
		number, _ := ghVar(args, "number")
		switch {
		case strings.Contains(query, "blockedBy(first:") && number == "42":
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[]},"blocking":{"edges":[{"node":{"id":"I_10","url":"https://github.com/owner/repo/issues/10"}}]}}}}}`, nil
		case strings.Contains(query, "blockedBy(first:"):
			return `{"data":{"repository":{"issue":{"blockedBy":{"edges":[{"node":{"id":"I_42","url":"https://github.com/owner/repo/issues/42"}}]},"blocking":{"edges":[]}}}}}`, nil
		case strings.Contains(query, "removeBlockedBy"):
			removed = true
			return `{"data":{"removeBlockedBy":{"clientMutationId":""}}}`, nil
		default:
			return `{"data":{"repository":{"issue":{"id":"I_` + number + `"}}}}`, nil
		}
	}
	dir := t.TempDir()
	if err := saveDepBaseline(dir, "github:owner/repo", &DependencyBaseline{
		BlockedBy: map[string]string{"owner/repo:10": "I_10"},
		Blocks:    map[string]string{"owner/repo:10": "I_10"},
	}); err != nil {
		t.Fatalf("saveDepBaseline: %v", err)
	}
	result, err := DepSync(context.Background(), DepSyncOptions{
		ChangeDir: dir,
		Provider:  NewGitHubProviderFuncWithRepo("owner/repo", fake),
		Ref:       Ref{Provider: "github:owner/repo", ID: "42", URL: "https://github.com/owner/repo/issues/42"},
		Blocks:    []Ref{{Provider: "github:owner/repo", ID: "10", URL: "https://github.com/owner/repo/issues/10"}},
	})
	if err != nil {
		t.Fatalf("DepSync: %v", err)
	}
	if removed || len(result.Removed) > 0 || len(result.PulledIn) > 0 || len(result.Added) > 0 {
		t.Errorf("blocking edge misread as blocked-by: removed=%v result=%+v", removed, result)
	}
}

// TestDependencyReport verifies that dependency sync outcomes become sync
// output lines, with every error a failure line.
func TestDependencyReport(t *testing.T) {
	actions, failures := dependencyReport(&DepSyncResult{
		Added:    []string{"owner/repo:5", "(blocks)owner/repo:10"},
		Removed:  []string{"owner/repo:7"},
		PulledIn: []string{"owner/repo:9"},
		Errors:   []error{errors.New("addBlockedBy owner/repo:5: boom")},
	}, nil)
	wantActions := []string{
		"dependency: blocked by owner/repo:5",
		"dependency: blocks owner/repo:10",
		"dependency removed: blocked by owner/repo:7",
		"dependency on GitHub only: blocked by owner/repo:9 (add it to links.md to keep it)",
	}
	if strings.Join(actions, "\n") != strings.Join(wantActions, "\n") {
		t.Errorf("actions = %q, want %q", actions, wantActions)
	}
	if len(failures) != 1 || failures[0] != "dependency: addBlockedBy owner/repo:5: boom" {
		t.Errorf("failures = %q", failures)
	}

	_, failures = dependencyReport(nil, errors.New("read dependencies: nope"))
	if len(failures) != 1 || !strings.Contains(failures[0], "read dependencies: nope") {
		t.Errorf("DepSync error not reported: %q", failures)
	}
}

// TestDependencyPreview verifies the dry-run listing of links.md edges.
func TestDependencyPreview(t *testing.T) {
	got := dependencyPreview(
		[]Ref{{Provider: "github:owner/repo", ID: "5", URL: "https://github.com/owner/repo/issues/5"}},
		[]Ref{{Provider: "github:owner/other", ID: "10", URL: "https://github.com/owner/other/issues/10"}},
	)
	want := []string{"dependency: ensure blocked by owner/repo:5", "dependency: ensure blocks owner/other:10"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("preview = %q, want %q", got, want)
	}
}
