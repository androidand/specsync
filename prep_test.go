package specsync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func prepFor(t *testing.T, clone string, o PrepOptions) PrepReport {
	t.Helper()
	o.Dir = clone
	rep, err := PreparePR(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func checkOf(rep PrepReport, name string) PrepCheck {
	for _, c := range rep.Checks {
		if c.Name == name {
			return c
		}
	}
	return PrepCheck{}
}

func stampGates(t *testing.T, clone string) {
	t.Helper()
	path, err := gateStampPath(context.Background(), clone)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(gitFixture(t, clone, "rev-parse", "HEAD")+"\n"), 0o644)
}

// validChange is a change folder outside the clone with a proposal and the
// given tasks, so the valid check passes.
func validChange(t *testing.T, tasks string) *Change {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "add-x")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "proposal.md"), []byte("# Add x\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "tasks.md"), []byte(tasks), 0o644)
	return &Change{Slug: "add-x", Dir: dir, TasksMarkdown: tasks}
}

var withGates = Ways{Gates: []Gate{{Name: "t", Run: "true"}}}

func TestPrepPassesWhenEverythingHolds(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	commitFile(t, clone, "x.txt", "x")
	stampGates(t, clone)
	change := validChange(t, "- [x] 1.1 a\n- [x] 1.2 b\n")
	rep := prepFor(t, clone, PrepOptions{Ways: withGates, Change: change})
	if !rep.Passed {
		t.Fatalf("%+v", rep)
	}
	for _, n := range []string{"branch", "tree", "tasks", "valid", "fresh", "gates", "size"} {
		if checkOf(rep, n).Status != "pass" {
			t.Errorf("%s: %+v", n, checkOf(rep, n))
		}
	}
}

func TestPrepNamesTheGatesStepWhenNoValidStamp(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	commitFile(t, clone, "x.txt", "x")
	rep := prepFor(t, clone, PrepOptions{Ways: withGates})
	c := checkOf(rep, "gates")
	if rep.Passed || c.Status != "fail" || !strings.Contains(c.Detail, "specsync gates") {
		t.Fatalf("%+v", rep)
	}
	stampGates(t, clone)
	commitFile(t, clone, "y.txt", "y")
	if c := checkOf(prepFor(t, clone, PrepOptions{Ways: withGates}), "gates"); c.Status != "fail" {
		t.Fatalf("a stamp for an older commit is stale: %+v", c)
	}
}

func TestPrepFailsOnOpenTasksDirtyTreeBehindBaseAndOversize(t *testing.T) {
	clone, origin := repoWithOrigin(t)
	commitFile(t, clone, "x.txt", "x")
	stampGates(t, clone)
	os.WriteFile(filepath.Join(clone, "a.txt"), []byte("dirty\n"), 0o644)
	advanceRemote(t, origin, "main", "m.txt", "m")
	gitFixture(t, clone, "fetch", "-q")
	rep := prepFor(t, clone, PrepOptions{Ways: withGates, Change: &Change{TasksMarkdown: "- [x] a\n- [ ] b\n"}, BudgetFlag: "files=0,commits=0,lines=0"})
	for name, want := range map[string]string{"tree": "fail", "tasks": "fail", "fresh": "fail", "size": "pass"} {
		if got := checkOf(rep, name).Status; got != want {
			t.Errorf("%s = %s, want %s: %+v", name, got, want, checkOf(rep, name))
		}
	}
	if !strings.Contains(checkOf(rep, "tasks").Detail, "1 of 2") {
		t.Errorf("tasks detail = %q", checkOf(rep, "tasks").Detail)
	}
}

func TestPrepSizeOverBudgetFailsAndNoGatesOrChangeAreSkipped(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	for _, f := range []string{"1.txt", "2.txt", "3.txt"} {
		commitFile(t, clone, f, f)
	}
	rep := prepFor(t, clone, PrepOptions{BudgetFlag: "files=2"})
	if c := checkOf(rep, "size"); c.Status != "fail" || !strings.Contains(c.Detail, "files 3 > 2") {
		t.Fatalf("%+v", c)
	}
	if checkOf(rep, "gates").Status != "skipped" || checkOf(rep, "tasks").Status != "skipped" {
		t.Fatalf("no gates and no change are skipped, not failed: %+v", rep)
	}
}

func TestPrepAFailedSizeAnalysisIsAFailedCheckNotASkip(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	commitFile(t, clone, "x.txt", "x")
	rep := prepFor(t, clone, PrepOptions{analyze: func(context.Context, string, string, string, []string) (*BranchSize, []string, error) {
		return nil, nil, errors.New("git exploded")
	}})
	c := checkOf(rep, "size")
	if c.Status != "fail" || !strings.Contains(c.Detail, "could not measure") || !strings.Contains(c.Detail, "git exploded") || c.Waivable {
		t.Fatalf("%+v", c)
	}
	if rep.Passed {
		t.Fatal("an unmeasurable branch is not ready")
	}
}

func TestPrepOnlyARealOverBudgetResultIsWaivable(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	commitFile(t, clone, "1.txt", "1")
	commitFile(t, clone, "2.txt", "2")
	if c := checkOf(prepFor(t, clone, PrepOptions{BudgetFlag: "commits=1"}), "size"); c.Status != "fail" || !c.Waivable {
		t.Fatalf("over budget is waivable: %+v", c)
	}
	if c := checkOf(prepFor(t, clone, PrepOptions{BudgetFlag: "commits=abc"}), "size"); c.Status != "fail" || c.Waivable {
		t.Fatalf("a budget that does not parse is never waivable: %+v", c)
	}
}

func TestPrepMeasuresAgainstTheBaseGivenAndMarksAnUnmeasurableBaseAsBlocking(t *testing.T) {
	clone, origin := repoWithOrigin(t)
	commitFile(t, clone, "x.txt", "x")
	advanceRemote(t, origin, "main", "m.txt", "m")
	gitFixture(t, clone, "fetch", "-q")
	if c := checkOf(prepFor(t, clone, PrepOptions{Base: "origin/main"}), "fresh"); c.Status != "fail" || !strings.Contains(c.Detail, "origin/main") {
		t.Fatalf("freshness must use the base the pull request will use: %+v", c)
	}
	gitFixture(t, clone, "remote", "set-head", "origin", "-d")
	rep := prepFor(t, clone, PrepOptions{})
	for _, name := range []string{"fresh", "size"} {
		if c := checkOf(rep, name); c.Status != "skipped" || !c.Blocking {
			t.Errorf("%s with no measurable base must be skipped and blocking: %+v", name, c)
		}
	}
	if c := checkOf(rep, "gates"); c.Status != "skipped" || c.Blocking {
		t.Errorf("no gates configured is fine: %+v", c)
	}
	if c := checkOf(rep, "tasks"); c.Status != "skipped" || !c.Blocking || !strings.Contains(c.Detail, "-confirm tasks") {
		t.Errorf("no matched change cannot be read as tasks done: %+v", c)
	}
}

func TestPrepReportsALoosenedBudgetAsAnOverrideTheCallerMustAcknowledge(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	commitFile(t, clone, "x.txt", "x")
	cases := []struct {
		name string
		o    PrepOptions
		env  string
		want string
	}{
		{"flag removes a limit", PrepOptions{BudgetFlag: "files=0"}, "", "-budget"},
		{"flag raises a limit", PrepOptions{BudgetFlag: "lines=5000"}, "", "-budget"},
		{"env loosens", PrepOptions{}, "commits=0", BudgetEnv},
		{"the branch's own budget line loosens", PrepOptions{BudgetLine: "files<=500"}, "", "budget line"},
		{"exclude hides files", PrepOptions{Exclude: []string{"*.txt"}}, "", "-exclude"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(BudgetEnv, c.env)
			chk := checkOf(prepFor(t, clone, c.o), "size")
			if !chk.Overridden || !strings.Contains(chk.Detail, "budget overridden") || !strings.Contains(chk.Detail, c.want) {
				t.Fatalf("%+v", chk)
			}
		})
	}
	t.Setenv(BudgetEnv, "")
	for _, o := range []PrepOptions{{}, {BudgetFlag: "files=5"}, {BudgetLine: "lines<=100"}} {
		if chk := checkOf(prepFor(t, clone, o), "size"); chk.Overridden {
			t.Fatalf("a tighter or default budget is not an override: %+v", chk)
		}
	}
}

func TestPrepFailsOnTheDefaultBranchAndADetachedHead(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	gitFixture(t, clone, "checkout", "-q", "main")
	rep := prepFor(t, clone, PrepOptions{})
	if c := checkOf(rep, "branch"); rep.Passed || c.Status != "fail" || !strings.Contains(c.Detail, "default branch") {
		t.Fatalf("%+v", rep)
	}
	gitFixture(t, clone, "checkout", "-q", "feature")
	if c := checkOf(prepFor(t, clone, PrepOptions{Base: "origin/feature"}), "branch"); c.Status != "fail" || !strings.Contains(c.Detail, "base") {
		t.Fatalf("a branch that is its own base cannot be opened: %+v", c)
	}
	gitFixture(t, clone, "checkout", "-q", "--detach")
	if c := checkOf(prepFor(t, clone, PrepOptions{}), "branch"); c.Status != "fail" || !strings.Contains(c.Detail, "detached") {
		t.Fatalf("%+v", c)
	}
}

func TestPrepValidatesTheMatchedChangeAndIsNAWithoutOne(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	commitFile(t, clone, "x.txt", "x")
	change := validChange(t, "- [x] 1.1 a\n")
	os.Remove(filepath.Join(change.Dir, "tasks.md"))
	rep := prepFor(t, clone, PrepOptions{Change: change})
	if c := checkOf(rep, "valid"); rep.Passed || c.Status != "fail" || !strings.Contains(c.Detail, "tasks.md") {
		t.Fatalf("%+v", rep)
	}
	c := checkOf(prepFor(t, clone, PrepOptions{}), "valid")
	if c.Status != "skipped" || c.Blocking || !strings.Contains(c.Detail, "n/a") {
		t.Fatalf("no matched change is n/a, not a failure: %+v", c)
	}
}

func TestPrepReportsAnOpenRequestAsInfoWithoutFailing(t *testing.T) {
	clone, _ := repoWithOrigin(t)
	commitFile(t, clone, "x.txt", "x")
	change := validChange(t, "- [x] 1.1 a\n")
	asked := ""
	open := func(_ context.Context, branch string) (ChangeRequest, error) {
		asked = branch
		return ChangeRequest{Number: 5, URL: "https://example.test/pull/5"}, nil
	}
	rep := prepFor(t, clone, PrepOptions{Change: change, OpenRequest: open})
	c := checkOf(rep, "request")
	if !rep.Passed || c.Status != "info" || !strings.Contains(c.Detail, "https://example.test/pull/5") || asked != "feature" {
		t.Fatalf("asked %q: %+v", asked, rep)
	}
	none := func(context.Context, string) (ChangeRequest, error) { return ChangeRequest{}, nil }
	if c := checkOf(prepFor(t, clone, PrepOptions{OpenRequest: none}), "request"); c.Status != "pass" {
		t.Fatalf("%+v", c)
	}
	failing := func(context.Context, string) (ChangeRequest, error) { return ChangeRequest{}, errors.New("offline") }
	if c := checkOf(prepFor(t, clone, PrepOptions{OpenRequest: failing}), "request"); c.Status != "skipped" || !strings.Contains(c.Detail, "offline") {
		t.Fatalf("%+v", c)
	}
	gitFixture(t, clone, "checkout", "-q", "main")
	asked = ""
	if c := checkOf(prepFor(t, clone, PrepOptions{OpenRequest: open}), "request"); c.Name != "" || asked != "" {
		t.Fatalf("the default branch is not looked up: %+v", c)
	}
}

func TestCheckPRTextNamesTheForbiddenLineAndDoctorRejectsABadPattern(t *testing.T) {
	w, issues := ParseWays([]byte("save:\n  forbid_trailers: [Co-Authored-By]\npr:\n  forbid_title: [\"^wip\"]\n  forbid_body:\n    - \"^Generated with\"\n"))
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	if err := CheckPRText("Add x", "## Why\n\nBecause.\n", w); err != nil {
		t.Fatalf("clean text: %v", err)
	}
	if err := CheckPRText("WIP: add x", "", w); err == nil || !strings.Contains(err.Error(), "pr.forbid_title") {
		t.Fatalf("title: %v", err)
	}
	err := CheckPRText("Add x", "Body.\n\ngenerated with a tool\n", w)
	if err == nil || !strings.Contains(err.Error(), `"generated with a tool"`) || !strings.Contains(err.Error(), "pr.forbid_body") {
		t.Fatalf("body, case-insensitive: %v", err)
	}
	err = CheckPRText("Add x", "Body.\n\nco-authored-by: Someone <a@b.c>\n", w)
	if err == nil || !strings.Contains(err.Error(), "save.forbid_trailers") || !strings.Contains(err.Error(), "Someone") {
		t.Fatalf("trailer: %v", err)
	}
	if err := CheckPRText("Add x", "Co-Authored-By: x\n", Ways{}); err != nil {
		t.Fatalf("no trailer is forbidden without save.forbid_trailers: %v", err)
	}
	if _, issues := ParseWays([]byte("pr:\n  forbid_body: [\"(unclosed\"]\n")); len(issues) != 1 || issues[0].Key != "pr.forbid_body" {
		t.Fatalf("a pattern that does not compile is a config issue: %v", issues)
	}
	bad := Ways{PR: PRConfig{ForbidBody: []string{"(unclosed"}}}
	if err := CheckPRText("Add x", "anything\n", bad); err == nil || !strings.Contains(err.Error(), "does not compile") {
		t.Fatalf("a pattern that does not compile is never skipped: %v", err)
	}
}
