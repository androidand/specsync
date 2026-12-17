package specsync

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// resolveFixture is one repository where issue 12, its change add-widget, the
// pull request 34 that closes it, the author's worktree and a review worktree
// whose branch is not the PR head all belong together.
func resolveFixture(t *testing.T) (main, own, review string, gh func(context.Context, ...string) (string, error)) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	root := t.TempDir()
	main = filepath.Join(root, "widgets")
	own = filepath.Join(root, "worktrees", "12-add-widget")
	review = filepath.Join(root, "worktrees", "review-34-add-widget")
	mustWrite(t, filepath.Join(main, "openspec", "changes", "add-widget", "proposal.md"), "# Add widget\n")
	gitIn2(t, root, "init", "-q", "-b", "main", main)
	gitIn2(t, main, "-c", "user.email=t@t", "-c", "user.name=t", "add", ".")
	gitIn2(t, main, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "init")
	gitIn2(t, main, "remote", "add", "origin", "https://github.com/acme/widgets.git")
	gitIn2(t, main, "worktree", "add", "-q", "-b", "feat/12-add-widget", own)
	gitIn2(t, main, "worktree", "add", "-q", "-b", "chore/review-34-add-widget", review)
	mustWrite(t, filepath.Join(main, "openspec", "changes", "add-widget", ".specsync", "refs.json"),
		`{"github":{"provider":"github","id":"12","url":"https://github.com/acme/widgets/issues/12"}}`)

	issue := `{"number":12,"title":"Add widget","state":"OPEN","url":"https://github.com/acme/widgets/issues/12"}`
	pr := `{"number":34,"title":"feat: add widget","state":"OPEN","url":"https://github.com/acme/widgets/pull/34","headRefName":"feat/12-add-widget"}`
	gh = func(_ context.Context, args ...string) (string, error) {
		a := strings.Join(args, " ")
		switch {
		case strings.HasSuffix(a, "n=12"):
			return `{"data":{"repository":{"issueOrPullRequest":{"__typename":"Issue",` + issue[1:len(issue)-1] +
				`,"closedByPullRequestsReferences":{"nodes":[` + pr + `]}}}}}`, nil
		case strings.HasSuffix(a, "n=34"):
			return `{"data":{"repository":{"issueOrPullRequest":{"__typename":"PullRequest",` + pr[1:len(pr)-1] +
				`,"closingIssuesReferences":{"nodes":[` + issue + `]}}}}}`, nil
		case strings.Contains(a, "--head feat/12-add-widget"):
			return `[` + pr[:len(pr)-1] + `,"closingIssuesReferences":[` + issue + `]}]`, nil
		case strings.HasPrefix(a, "pr list") && strings.Contains(a, "--search"):
			return `[` + pr + `]`, nil
		case strings.HasPrefix(a, "issue list") && strings.Contains(a, "--search"):
			return `[` + issue + `]`, nil
		case strings.HasPrefix(a, "api graphql"):
			return `{"data":{"repository":{"issueOrPullRequest":null}}}`, nil
		}
		return "[]", nil
	}
	return main, own, review, gh
}

type resolved4 struct {
	Issues, PRs []int
	Changes     []string
	Worktrees   []string
}

func summary(r *Resolution) resolved4 {
	var s resolved4
	for _, i := range r.Issues {
		s.Issues = append(s.Issues, i.Number)
	}
	for _, p := range r.PRs {
		s.PRs = append(s.PRs, p.Number)
	}
	s.Changes = r.Changes
	for _, w := range r.Worktrees {
		s.Worktrees = append(s.Worktrees, filepath.Base(w.Path))
	}
	return s
}

func TestResolve_EveryIdentifierReachesTheSameWork(t *testing.T) {
	main, own, review, gh := resolveFixture(t)
	want := resolved4{Issues: []int{12}, PRs: []int{34}, Changes: []string{"add-widget"},
		Worktrees: []string{"12-add-widget", "review-34-add-widget"}}
	cases := map[string]string{
		"34":              "number",
		"#12":             "number",
		"acme/widgets#34": "pr",
		"https://github.com/acme/widgets/pull/34/files": "pr",
		"https://github.com/acme/widgets/issues/12":     "issue",
		"feat/12-add-widget":                            "branch",
		"chore/review-34-add-widget":                    "branch",
		review:                                          "worktree",
		filepath.Join(own, "openspec"):                  "worktree",
		"add-widget":                                    "change",
		"add widget":                                    "text",
	}
	for q, kind := range cases {
		t.Run(q, func(t *testing.T) {
			r := Resolve(context.Background(), q, ResolveOptions{Dir: main, run: gh})
			if got := summary(r); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v (status %v)", got, want, r.Status)
			}
			wantKind := kind
			if kind == "number" {
				wantKind = map[string]string{"34": "pr", "#12": "issue"}[q]
			}
			if r.Kind != wantKind || r.Repo != "acme/widgets" {
				t.Errorf("kind %q repo %q, want %q acme/widgets", r.Kind, r.Repo, wantKind)
			}
		})
	}
}

func TestResolve_FromAReviewWorktreeFindsThePR(t *testing.T) {
	_, _, review, gh := resolveFixture(t)
	r := Resolve(context.Background(), review, ResolveOptions{Dir: review, run: gh})
	if len(r.PRs) == 0 || r.PRs[0].Number != 34 || r.PRs[0].Branch != "feat/12-add-widget" {
		t.Fatalf("PRs = %+v", r.PRs)
	}
	for _, w := range r.Worktrees {
		if w.PR != 34 {
			t.Errorf("worktree %s is for PR %d, want 34", w.Branch, w.PR)
		}
	}
}

func TestResolve_OfflineUsesLocalFactsOnly(t *testing.T) {
	main, _, _, _ := resolveFixture(t)
	fail := func(context.Context, ...string) (string, error) { return "", fmt.Errorf("gh must not run") }
	r := Resolve(context.Background(), "34", ResolveOptions{Dir: main, Offline: true, run: fail})
	if got := summary(r); !reflect.DeepEqual(got.Worktrees, []string{"review-34-add-widget"}) || len(got.PRs) != 0 || r.Kind != "number" {
		t.Errorf("got %+v kind %q", got, r.Kind)
	}
	r = Resolve(context.Background(), "add-widget", ResolveOptions{Dir: main, Offline: true, run: fail})
	if got := summary(r); !reflect.DeepEqual(got.Worktrees, []string{"12-add-widget"}) || len(r.Status) != 0 {
		t.Errorf("got %+v status %v", got, r.Status)
	}
}

func TestResolve_GitHubFailureIsNotedNotFatal(t *testing.T) {
	main, _, _, _ := resolveFixture(t)
	down := func(context.Context, ...string) (string, error) { return "", fmt.Errorf("HTTP 503") }
	r := Resolve(context.Background(), "feat/12-add-widget", ResolveOptions{Dir: main, run: down})
	if len(r.Worktrees) != 1 || len(r.Status) != 1 || !strings.Contains(r.Status[0], "503") {
		t.Errorf("worktrees %+v status %v", r.Worktrees, r.Status)
	}
}

func TestResolve_ABranchIsForThePRItHeadsNotOneItsNameMentions(t *testing.T) {
	main, _, _, gh := resolveFixture(t)
	notes := filepath.Join(filepath.Dir(main), "worktrees", "review-34-notes")
	gitIn2(t, main, "worktree", "add", "-q", "-b", "docs/review-34-notes", notes)
	own := `{"number":50,"title":"notes","state":"OPEN","url":"https://github.com/acme/widgets/pull/50","headRefName":"docs/review-34-notes"}`
	fork := `{"number":51,"state":"OPEN","url":"https://github.com/acme/widgets/pull/51","headRefName":"docs/review-34-notes","isCrossRepository":true}`
	run := func(ctx context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "--head docs/review-34-notes") {
			return "[" + own + "," + fork + "]", nil
		}
		return gh(ctx, args...)
	}
	r := Resolve(context.Background(), ".", ResolveOptions{Dir: notes, run: run})
	if r.Kind != "worktree" || len(r.Worktrees) == 0 {
		t.Fatalf("kind %q worktrees %+v", r.Kind, r.Worktrees)
	}
	for _, w := range r.Worktrees {
		if w.Branch == "docs/review-34-notes" && w.PR != 50 {
			t.Errorf("worktree is for PR %d, want its own 50", w.PR)
		}
	}
	for _, p := range r.PRs {
		if p.Number == 51 {
			t.Error("a fork's PR with the same head name is not this branch's")
		}
	}
}

func TestResolve_AnotherRepositoryHasNoLocalWorktrees(t *testing.T) {
	main, _, _, gh := resolveFixture(t)
	r := Resolve(context.Background(), "other/repo#12", ResolveOptions{Dir: main, run: gh})
	if r.Repo != "other/repo" || len(r.Worktrees) != 0 || len(r.Issues) != 0 {
		t.Errorf("got repo %q %+v", r.Repo, summary(r))
	}
}
