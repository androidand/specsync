package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	specsync "github.com/androidand/specsync"
)

type prCmd struct {
	openspec, storeFlag *string
	change, budget      *string
	exclude             stringSlice
	confirm             stringSlice
	title, bodyFile     *string
	base                *string
	draft, dryRun       *bool
	push, sync          *bool
	asJSON              *bool
	rootArgs            []string // the spec-root flags for the pr-body child
}

func init() { Register(&prCmd{}) }

func (*prCmd) Spec() Spec {
	return Spec{
		Name:     "pr",
		Group:    GroupReview,
		Summary:  "Check a branch is ready for a pull request (prep) and open one with a short generated body (open).",
		Intents:  []string{"open a pull request", "is my branch ready for review"},
		Mutates:  true,
		Workflow: AgentCommandWorkflow{Position: "pre-merge", RelatedBefore: []string{"gates", "update"}, RelatedAfter: []string{"status"}},
		Args:     []Arg{{Name: "verb", Description: "prep (check, read-only) or open (check, then create the pull request)", Required: true}},
		Safety: []string{
			"prep reads and changes nothing; it checks the branch is not the default branch, a clean tree, tasks done, the change valid, current with the base, gates stamped for HEAD and the size budget, and reports an open pull request",
			"open refuses unless prep passes, no pull request is open, the branch is pushed and every pr.confirm entry from openspec/specsync.yml is given with -confirm <name>",
			"open refuses a title or body line matching pr.forbid_title or pr.forbid_body, or a body trailer save.forbid_trailers forbids, before pushing or creating anything",
			"-confirm oversized acknowledges only a failed size check; no other failed check can be waived",
			"open pushes only with -push, through the same guards as save -push; -dry-run prints the title, body and command and changes nothing",
			"-sync sets the change's stage to in-review and syncs it after the request is created; a failure there is reported, the request stays",
		},
		Examples: []string{
			"specsync pr prep",
			"specsync pr open -dry-run",
			"specsync pr open -confirm tests-run -confirm manual-test",
			"specsync pr open -push -sync",
		},
	}
}

func (cm *prCmd) Flags(fs *flag.FlagSet) {
	cm.openspec, cm.storeFlag = addRootFlags(fs)
	cm.change = fs.String("change", "", "the change this branch belongs to (default: found from the branch name)")
	cm.budget = fs.String("budget", "", "size budget override, e.g. files=15,lines=400,commits=30")
	fs.Var(&cm.exclude, "exclude", "glob of paths left out of the size counts (repeatable)")
	fs.Var(&cm.confirm, "confirm", "open: a confirmation named in pr.confirm (repeatable), or oversized")
	cm.title = fs.String("title", "", "open: the title (default: the change's title)")
	cm.bodyFile = fs.String("body-file", "", "open: a body file to use instead of the generated one")
	cm.base = fs.String("base", "", "open: the base branch (default: the repository's default branch)")
	cm.draft = fs.Bool("draft", false, "open: create the pull request as a draft")
	cm.dryRun = fs.Bool("dry-run", false, "open: show what would be created and create nothing")
	cm.push = fs.Bool("push", false, "open: push the branch first, with the guards of save -push")
	cm.sync = fs.Bool("sync", false, "open: after creating the request, set the change's stage to in-review and sync it")
	cm.asJSON = fs.Bool("json", false, "prep: output as JSON")
}

func (cm *prCmd) Run(ctx context.Context, args []string) error {
	fs := flagSetFor(cm)
	if err := fs.Parse(reorderKnownFlags(fs, args)); err != nil {
		return err
	}
	cm.rootArgs = childRootArgs(fs, cm.openspec, cm.storeFlag)
	if fs.NArg() != 1 || (fs.Arg(0) != "prep" && fs.Arg(0) != "open") {
		return fmt.Errorf("usage: specsync pr prep or open (prep or open)")
	}
	verb := fs.Arg(0)
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	ways := loadWaysOrFail(configRoot(ctx, fs, cwd))
	baseName := strings.TrimPrefix(*cm.base, "origin/")
	if baseName == "" {
		if b, err := specsync.DefaultBase(ctx, cwd); err == nil {
			baseName = strings.TrimPrefix(b, "origin/")
		}
	}
	if baseName != "" {
		if err := validateBaseName(ctx, cwd, baseName); err != nil {
			return err
		}
	}
	baseRef := ""
	if baseName != "" {
		baseRef = "origin/" + baseName
	}
	if verb == "open" && !*cm.dryRun && baseName != "" {
		if out, err := exec.CommandContext(ctx, "git", "-C", cwd, "fetch", "--quiet", "origin", "refs/heads/"+baseName+":refs/remotes/origin/"+baseName).CombinedOutput(); err != nil {
			return fmt.Errorf("could not fetch origin/%s, so freshness and size cannot be trusted: %v: %s", baseName, err, strings.TrimSpace(string(out)))
		}
	}
	var change *specsync.Change
	if *cm.change != "" {
		change = mutableChange(resolveRoot(fs, cm.openspec, cm.storeFlag).Dir, *cm.change, false)
	} else {
		change = matchedChange(ctx, fs, cm.openspec, cm.storeFlag, cwd, "HEAD")
	}
	line := ""
	if change != nil {
		line = specsync.BudgetLineForBranch(change.Dir, branchName(ctx, cwd, "HEAD"))
	}
	rep, err := specsync.PreparePR(ctx, specsync.PrepOptions{Dir: cwd, Ways: ways, Change: change, BudgetFlag: *cm.budget, BudgetLine: line, Exclude: cm.exclude, Base: baseRef, OpenRequest: openRequestLookup("")})
	if err != nil {
		return err
	}
	if verb == "prep" {
		if *cm.asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(rep)
		} else {
			printPrep(rep)
		}
		if !rep.Passed {
			os.Exit(1)
		}
		return nil
	}
	return cm.open(ctx, cwd, ways, change, rep, baseName)
}

func printPrep(rep specsync.PrepReport) {
	for _, c := range rep.Checks {
		fmt.Printf("  %-8s %-8s %s\n", c.Status, c.Name, c.Detail)
	}
	if rep.Passed {
		fmt.Println("specsync: ready for a pull request")
	} else {
		fmt.Println("specsync: not ready for a pull request")
	}
}

func (cm *prCmd) open(ctx context.Context, cwd string, ways specsync.Ways, change *specsync.Change, rep specsync.PrepReport, base string) error {
	var blocked []string
	for _, c := range rep.Checks {
		if c.Name == "request" && c.Status == "info" {
			blocked = append(blocked, "a pull request is already open: "+c.Detail)
			continue
		}
		if c.Overridden && !slices.Contains(cm.confirm, "oversized") {
			blocked = append(blocked, c.Name+": "+c.Detail+" (acknowledge with -confirm oversized)")
			continue
		}
		if c.Status == "skipped" && c.Blocking && !slices.Contains(cm.confirm, c.Name) {
			blocked = append(blocked, c.Name+" was skipped and could not be measured ("+c.Detail+"); fix that or acknowledge it with -confirm "+c.Name)
			continue
		}
		if c.Status != "fail" {
			continue
		}
		if c.Waivable && slices.Contains(cm.confirm, "oversized") {
			continue
		}
		blocked = append(blocked, c.Name+": "+c.Detail)
	}
	if len(blocked) > 0 {
		printPrep(rep)
		return fmt.Errorf("not opening a pull request: %s", strings.Join(blocked, "; "))
	}
	var missing []string
	for _, want := range ways.PR.Confirm {
		if !slices.Contains(cm.confirm, want) {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing confirmation: %s (pass -confirm <name> for each once it is true)", strings.Join(missing, ", "))
	}
	if *cm.sync && change == nil {
		return fmt.Errorf("-sync needs the change this branch belongs to; pass -change <slug>")
	}
	if base == "" {
		return fmt.Errorf("cannot tell the base branch; pass -base")
	}
	title, body, err := cm.titleAndBody(ctx, change)
	if err != nil {
		return err
	}
	if err := specsync.CheckPRText(title, body, ways); err != nil {
		return fmt.Errorf("not opening a pull request: %w", err)
	}
	branch := branchName(ctx, cwd, "HEAD")
	if *cm.push {
		hint := "push it yourself (specsync save -push -push-to-request), then run pr open without -push"
		if err := specsync.PushGuardsHint(ctx, cwd, branch, false, requestFromPrep(rep), hint); err != nil {
			return err
		}
		if *cm.dryRun {
			fmt.Printf("DRY RUN — would push %s\n", branch)
		} else if err := specsync.PushBranch(ctx, cwd, branch); err != nil {
			return err
		} else {
			fmt.Println("specsync: pushed", branch)
		}
	} else {
		ls, err := specsync.CollectLocalState(ctx, cwd, specsync.LocalStateOptions{})
		if err != nil {
			return err
		}
		if ls.Upstream == "" || ls.Ahead > 0 || ls.UpstreamGone {
			return fmt.Errorf("%s is not pushed: push it first (specsync save -push, or pr open -push), then open", branch)
		}
	}
	args := []string{"pr", "create", "--title", title, "--body-file", "-", "--base", base, "--head", branch}
	if *cm.draft {
		args = append(args, "--draft")
	}
	if *cm.dryRun {
		fmt.Printf("DRY RUN — would run: gh %s\ntitle: %s\n--- body ---\n%s\n", strings.Join(args, " "), title, body)
		if *cm.sync {
			fmt.Printf("DRY RUN — would then set %s to %s and sync it\n", change.Slug, specsync.StageInReview)
		}
		return nil
	}
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = cwd
	cmd.Stdin = strings.NewReader(body)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gh pr create: %v: %s", err, strings.TrimSpace(errb.String()))
	}
	fmt.Print(out.String())
	if *cm.sync {
		if err := cm.markInReview(ctx, change); err != nil {
			return fmt.Errorf("the pull request was created, but -sync failed: %w", err)
		}
	}
	return nil
}

// requestFromPrep answers the push guards' open-request question from prep's
// request check, so the lookup is not run twice.
func requestFromPrep(rep specsync.PrepReport) func(context.Context, string) (int, error) {
	return func(context.Context, string) (int, error) {
		for _, c := range rep.Checks {
			if c.Name != "request" {
				continue
			}
			if c.Status == "skipped" {
				return 0, errors.New(strings.TrimPrefix(c.Detail, specsync.RequestUnknown))
			}
			return 0, nil
		}
		return 0, errors.New("not checked")
	}
}

// markInReview sets the change's stage to in-review, then syncs the change so
// its issue shows the new stage.
func (cm *prCmd) markInReview(ctx context.Context, change *specsync.Change) error {
	meta := changeMetadata(change)
	stage := specsync.StageInReview
	meta.Stage = &stage
	if err := specsync.SaveChangeMetadata(change.Dir, meta); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(change.Dir, ".status")) // legacy stage file, as set-stage does
	fmt.Printf("specsync: %s → %s\n", change.Slug, stage)
	metaPath := filepath.Join(change.Dir, ".specsync", "metadata.json")
	if exec.CommandContext(ctx, "git", "-C", change.Dir, "ls-files", "--error-unmatch", "--", metaPath).Run() == nil {
		fmt.Printf("specsync: %s is tracked and now changed: commit it (specsync save) before the next pr prep\n", metaPath)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	syncArgs := []string{"-change", change.Slug, "-openspec", *cm.openspec}
	if *cm.storeFlag != "" {
		syncArgs = append(syncArgs, "-store", *cm.storeFlag)
	}
	sync := exec.CommandContext(ctx, exe, syncArgs...)
	sync.Stdout, sync.Stderr = os.Stdout, os.Stderr
	return sync.Run()
}

func (cm *prCmd) titleAndBody(ctx context.Context, change *specsync.Change) (title, body string, err error) {
	title = *cm.title
	if title == "" && change != nil {
		title = change.Title
	}
	if title == "" {
		return "", "", fmt.Errorf("no title: pass -title, or run from a branch that matches a change")
	}
	if *cm.bodyFile != "" {
		b, err := os.ReadFile(*cm.bodyFile)
		return title, string(b), err
	}
	if change == nil {
		return "", "", fmt.Errorf("no change matched this branch: pass -body-file")
	}
	exe, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	genArgs := append([]string{"pr-body", "-change", change.Slug, "-template"}, cm.rootArgs...)
	gen := exec.CommandContext(ctx, exe, genArgs...)
	var out, errb bytes.Buffer
	gen.Stdout, gen.Stderr = &out, &errb
	if err := gen.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "specsync: the body has no closing reference (%s)\n", strings.TrimSpace(errb.String()))
		abs, _ := filepath.Abs(*cm.openspec)
		repoRoot := filepath.Dir(abs)
		ways, _ := specsync.LoadWays(repoRoot)
		_, tpl, terr := specsync.FindPRTemplate(repoRoot, ways.Text)
		if terr != nil {
			return "", "", terr
		}
		return title, specsync.RenderPRBody(specsync.PRBodyInput{Change: *change, Template: tpl, Size: branchSizeLine(ctx, repoTop(repoRoot)), Text: ways.Text}), nil
	}
	return title, out.String(), nil
}

// validateBaseName refuses a base that is not a plain branch name, so it can
// never be read as an option by git or gh.
func validateBaseName(ctx context.Context, cwd, name string) error {
	if name == "" || strings.HasPrefix(name, "-") {
		return fmt.Errorf("the base %q is not a branch name", name)
	}
	if out, err := exec.CommandContext(ctx, "git", "-C", cwd, "check-ref-format", "--branch", name).CombinedOutput(); err != nil {
		return fmt.Errorf("the base %q is not a valid branch name: %s", name, strings.TrimSpace(string(out)))
	}
	return nil
}
