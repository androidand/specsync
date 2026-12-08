package specsync

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// PrepOptions describes one `specsync pr prep`.
type PrepOptions struct {
	Dir  string
	Ways Ways
	// Change is the change the branch belongs to, nil when none matched.
	Change *Change
	// BudgetFlag and BudgetLine are the flag and the change or slice budget
	// line; ResolveBudget layers them with SPECSYNC_BUDGET.
	BudgetFlag, BudgetLine string
	Exclude                []string
	// Base is the ref the pull request will be measured against, for example
	// origin/main; empty means the repository's default base.
	Base string
	// OpenRequest finds the open pull request for a branch (Number 0 when
	// none); nil leaves the request check out.
	OpenRequest func(ctx context.Context, branch string) (ChangeRequest, error)
	// analyze measures the branch; nil means AnalyzeBranch.
	analyze func(ctx context.Context, dir, base, head string, exclude []string) (*BranchSize, []string, error)
}

// PrepCheck is one readiness check. Status is pass, fail, skipped, or info
// (reported, never failing).
type PrepCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	// Waivable is true only for a real over-budget result, which the caller may
	// acknowledge; analysis and configuration errors are never waivable.
	Waivable bool `json:"waivable,omitempty"`
	// Blocking marks a skipped check that must not be read as a pass: the
	// thing it checks could not be measured. A caller that opens a pull request
	// stops on it unless the check is acknowledged by name.
	Blocking bool `json:"blocking,omitempty"`
	// Overridden marks a size check that passed or failed under a budget looser
	// than the default, or with files excluded: a waiver the caller must
	// acknowledge before opening a pull request.
	Overridden bool `json:"overridden,omitempty"`
}

// PrepReport is the outcome of the checks. Passed is true when none failed.
type PrepReport struct {
	Checks []PrepCheck `json:"checks"`
	Passed bool        `json:"passed"`
	Head   string      `json:"head,omitempty"`
}

// PreparePR checks that the branch is ready for a pull request: not the
// default branch, a clean tree, tasks done, a valid change, current with its
// base, gates stamped for HEAD, and within the size budget. An open pull
// request is reported as info. It reads and changes nothing.
func PreparePR(ctx context.Context, o PrepOptions) (PrepReport, error) {
	var rep PrepReport
	head, err := gitIn(ctx, o.Dir, "rev-parse", "HEAD")
	if err != nil {
		return rep, err
	}
	rep.Head = head
	add := func(name, status, detail string) {
		rep.Checks = append(rep.Checks, PrepCheck{Name: name, Status: status, Detail: detail})
	}
	analyze := o.analyze
	if analyze == nil {
		analyze = AnalyzeBranch
	}

	branch, _ := gitIn(ctx, o.Dir, "rev-parse", "--abbrev-ref", "HEAD")
	switch {
	case branch == "" || branch == "HEAD":
		add("branch", "fail", "HEAD is detached: check out a branch")
	case IsDefaultBranch(ctx, o.Dir, branch):
		add("branch", "fail", branch+" is the default branch: work on a branch of its own")
	case o.Base != "" && branch == strings.TrimPrefix(o.Base, "origin/"):
		add("branch", "fail", branch+" is the base of the pull request: work on a branch of its own")
	default:
		add("branch", "pass", branch)
	}

	if st, err := gitIn(ctx, o.Dir, "status", "--porcelain", "--untracked-files=normal"); err != nil {
		add("tree", "fail", "could not read the working tree: "+err.Error())
	} else if st != "" {
		add("tree", "fail", "uncommitted changes: commit them with specsync save")
	} else {
		add("tree", "pass", "clean")
	}

	switch {
	case o.Change == nil:
		add("tasks", "skipped", "could not find the change for this branch; pass -change <slug> or acknowledge with -confirm tasks")
		rep.Checks[len(rep.Checks)-1].Blocking = true
	default:
		total, done := CountCheckboxes(o.Change.TasksMarkdown)
		switch {
		case total == 0:
			add("tasks", "fail", "no tasks listed in "+o.Change.Slug+"/tasks.md")
		case done < total:
			add("tasks", "fail", fmt.Sprintf("%d of %d tasks done in %s", done, total, o.Change.Slug))
		default:
			add("tasks", "pass", fmt.Sprintf("%d of %d tasks done", done, total))
		}
	}

	if o.Change == nil {
		add("valid", "skipped", "n/a: no change matched this branch")
	} else {
		var res ValidateResult
		validateChange(o.Change.Dir, o.Change.Slug, o.Change.Archived, &res)
		var msgs []string
		for _, i := range res.Issues {
			msgs = append(msgs, i.Field+": "+i.Error)
		}
		if len(msgs) > 0 {
			add("valid", "fail", "specsync validate: "+strings.Join(msgs, "; "))
		} else {
			add("valid", "pass", o.Change.Slug+" is valid")
		}
	}

	var size *BranchSize
	var sizeErr error
	ls, err := CollectLocalState(ctx, o.Dir, LocalStateOptions{Base: o.Base})
	switch {
	case err != nil:
		add("fresh", "fail", err.Error())
	case ls.Base == "":
		add("fresh", "skipped", "no base branch to compare with")
		rep.Checks[len(rep.Checks)-1].Blocking = true
	case ls.BehindBase > 0:
		add("fresh", "fail", fmt.Sprintf("%d commits behind %s: bring it current with specsync update", ls.BehindBase, ls.Base))
	case len(ls.Conflicts) > 0:
		add("fresh", "fail", "would conflict with "+ls.Base+" in "+strings.Join(ls.Conflicts, ", "))
	default:
		add("fresh", "pass", "current with "+ls.Base)
	}

	switch {
	case len(o.Ways.Gates) == 0:
		add("gates", "skipped", "no gates configured")
	case GatesPassedAt(ctx, o.Dir, head):
		add("gates", "pass", "gates passed for this commit")
	default:
		add("gates", "fail", "gates not run for HEAD: run specsync gates")
	}

	if ls != nil && ls.Base != "" {
		size, _, sizeErr = analyze(ctx, o.Dir, ls.Base, "HEAD", o.Exclude)
	}
	env := os.Getenv(BudgetEnv)
	budget, berr := ResolveBudget(o.BudgetFlag, o.BudgetLine, env)
	override := ""
	if berr == nil {
		override = budgetOverride(budget, o, env)
	}
	switch {
	case berr != nil:
		add("size", "fail", berr.Error())
	case sizeErr != nil:
		add("size", "fail", "could not measure: "+sizeErr.Error())
	case size == nil:
		add("size", "skipped", "no base branch to measure against")
		rep.Checks[len(rep.Checks)-1].Blocking = true
	default:
		if over := budget.Exceeded(size); len(over) > 0 {
			add("size", "fail", "over budget ("+strings.Join(over, ", ")+"): split it, see specsync slices")
			rep.Checks[len(rep.Checks)-1].Waivable = true
		} else {
			add("size", "pass", fmt.Sprintf("%d files, +%d -%d, %d commits", size.Files, size.Additions, size.Deletions, size.Commits))
		}
	}

	if sz := &rep.Checks[len(rep.Checks)-1]; override != "" && sz.Name == "size" && (sz.Status == "pass" || sz.Waivable) {
		sz.Overridden = true
		sz.Detail += "; budget overridden: " + override
	}

	if o.OpenRequest != nil && rep.Checks[0].Status == "pass" {
		switch r, err := o.OpenRequest(ctx, branch); {
		case err != nil:
			add("request", "skipped", RequestUnknown+err.Error())
		case r.Number > 0:
			add("request", "info", fmt.Sprintf("#%d is already open: %s", r.Number, r.URL))
		default:
			add("request", "pass", "no open pull request")
		}
	}

	rep.Passed = true
	for _, c := range rep.Checks {
		if c.Status == "fail" {
			rep.Passed = false
		}
	}
	return rep, nil
}

// budgetOverride says how the effective budget is looser than the default, or
// "" when it is not: a raised or removed limit, or files hidden by -exclude.
func budgetOverride(b Budget, o PrepOptions, env string) string {
	loose := func(v, def int) bool { return def > 0 && (v == 0 || v > def) }
	var how []string
	if loose(b.Files, DefaultBudget.Files) || loose(b.Lines, DefaultBudget.Lines) || loose(b.Commits, DefaultBudget.Commits) {
		if o.BudgetFlag != "" {
			how = append(how, "-budget "+o.BudgetFlag)
		}
		if env != "" {
			how = append(how, BudgetEnv+"="+env)
		}
		if o.BudgetLine != "" {
			how = append(how, "the branch's budget line "+o.BudgetLine)
		}
		if len(how) == 0 {
			how = append(how, "a looser budget")
		}
	}
	if len(o.Exclude) > 0 {
		how = append(how, "-exclude "+strings.Join(o.Exclude, ","))
	}
	return strings.Join(how, "; ")
}

// RequestUnknown starts the detail of a request check whose lookup failed.
const RequestUnknown = "could not tell whether a pull request is open: "

// CheckPRText refuses a title or body that `specsync pr open` must not send:
// a line matching pr.forbid_title or pr.forbid_body (case-insensitive), or a
// body trailer save.forbid_trailers forbids. The error names the line.
func CheckPRText(title, body string, w Ways) error {
	if line, p, err := forbiddenLine(title, w.PR.ForbidTitle); err != nil || p != "" {
		return forbidErr("the title", "pr.forbid_title", line, p, err)
	}
	if line, p, err := forbiddenLine(body, w.PR.ForbidBody); err != nil || p != "" {
		return forbidErr("the body line", "pr.forbid_body", line, p, err)
	}
	for _, line := range strings.Split(body, "\n") {
		if t := forbiddenTrailer(line, w.Save.ForbidTrailers); t != "" {
			return fmt.Errorf("the body line %q is a %s trailer, which save.forbid_trailers in %s forbids", strings.TrimSpace(line), t, SpecSyncConfigPath)
		}
	}
	return nil
}

func forbidErr(what, key, line, pattern string, err error) error {
	if err != nil {
		return fmt.Errorf("%s in %s does not compile: %w", key, SpecSyncConfigPath, err)
	}
	return fmt.Errorf("%s %q matches %q (%s in %s)", what, line, pattern, key, SpecSyncConfigPath)
}

// forbiddenLine finds the first line of text that matches one of patterns,
// each a case-insensitive regular expression matched per line.
func forbiddenLine(text string, patterns []string) (line, pattern string, err error) {
	var res []*regexp.Regexp
	for _, p := range patterns {
		re, err := regexp.Compile("(?i)" + p)
		if err != nil {
			return "", "", err
		}
		res = append(res, re)
	}
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimRight(l, "\r")
		for i, re := range res {
			if re.MatchString(l) {
				return l, patterns[i], nil
			}
		}
	}
	return "", "", nil
}
