package specsync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestListOpenPRs(t *testing.T) {
	p := NewGitHubProviderFunc(func(_ context.Context, args ...string) (string, error) {
		if args[0] == "pr" && args[1] == "list" {
			return `[{"number":123,"url":"https://github.com/o/r/pull/123","title":"feat: my feature","headRefName":"my-feature","body":"PR body"}]`, nil
		}
		return "", nil
	})

	prs, err := p.ListOpenPRs(context.Background())
	if err != nil {
		t.Fatalf("ListOpenPRs: %v", err)
	}
	if len(prs) != 1 {
		t.Fatalf("want 1 PR, got %d", len(prs))
	}
	if prs[0].Number != 123 {
		t.Errorf("number = %d, want 123", prs[0].Number)
	}
	if prs[0].URL != "https://github.com/o/r/pull/123" {
		t.Errorf("url = %q, want https://github.com/o/r/pull/123", prs[0].URL)
	}
	if prs[0].Merged {
		t.Errorf("open PR should not be merged")
	}
}

func TestListOpenPRsEmpty(t *testing.T) {
	p := NewGitHubProviderFunc(func(_ context.Context, args ...string) (string, error) {
		return "[]", nil
	})

	prs, err := p.ListOpenPRs(context.Background())
	if err != nil {
		t.Fatalf("ListOpenPRs: %v", err)
	}
	if len(prs) != 0 {
		t.Errorf("want 0 PRs, got %d", len(prs))
	}
}

func TestListRecentMergedPRs(t *testing.T) {
	p := NewGitHubProviderFunc(func(_ context.Context, args ...string) (string, error) {
		return `[{"number":100,"url":"https://github.com/o/r/pull/100","title":"fix: a bug","headRefName":"fix-bug","body":"PR body"}]`, nil
	})

	prs, err := p.ListRecentMergedPRs(context.Background())
	if err != nil {
		t.Fatalf("ListRecentMergedPRs: %v", err)
	}
	if len(prs) != 1 {
		t.Fatalf("want 1 PR, got %d", len(prs))
	}
	if prs[0].Number != 100 {
		t.Errorf("number = %d, want 100", prs[0].Number)
	}
	if !prs[0].Merged {
		t.Errorf("merged PR should have Merged = true")
	}
}

func TestListRecentMergedPRsEmpty(t *testing.T) {
	p := NewGitHubProviderFunc(func(_ context.Context, args ...string) (string, error) {
		return "[]", nil
	})

	prs, err := p.ListRecentMergedPRs(context.Background())
	if err != nil {
		t.Fatalf("ListRecentMergedPRs: %v", err)
	}
	if len(prs) != 0 {
		t.Errorf("want 0 PRs, got %d", len(prs))
	}
}

// A failed gh run keeps what gh printed on standard output apart from the
// combined output, so a GraphQL response with errors can still be read.
func TestRunGHKeepsStdoutOfAFailedRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as gh")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\necho '{\"data\":{}}'\necho 'gh: something erred' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err := runGH(context.Background(), "api", "graphql")
	var ge *GHError
	if !errors.As(err, &ge) {
		t.Fatalf("err = %v (%T), want a *GHError", err, err)
	}
	if strings.TrimSpace(ge.Stdout) != `{"data":{}}` {
		t.Errorf("stdout = %q, want only what gh printed there", ge.Stdout)
	}
	if !strings.Contains(err.Error(), "gh: something erred") || !strings.Contains(err.Error(), "gh api graphql") {
		t.Errorf("message = %q, want the command and gh's own words", err.Error())
	}
}
