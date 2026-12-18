package main

import (
	"context"
	"flag"
	"fmt"
	"os/exec"
	"strings"

	"github.com/androidand/specsync"
)

// epicCmd implements `specsync epic <title> [--repo owner/name] [--child
// <slug|owner/repo#N|url>]...`: mints (or converges onto) an epic
// coordination issue and wires every child — a local change slug or an
// existing issue reference, possibly cross-repo — to it. See
// openspec/changes/epic-scaffold-command for the full design.
type epicCmd struct {
	openspec  *string
	storeFlag *string
	repo      *string
	children  stringSlice
	dryRun    *bool
	labels    *bool
}

func init() { Register(&epicCmd{}) }

func (*epicCmd) Spec() Spec {
	return Spec{
		Name:     "epic",
		Group:    GroupPlan,
		Summary:  "Create a coordination issue and wire children to it.",
		Mutates:  true,
		Workflow: AgentCommandWorkflow{Position: "plan", RelatedBefore: []string{"changes"}, RelatedAfter: []string{"sync"}},
		Safety: []string{
			"Use -dry-run to preview before creating or editing issues",
			"Re-running with the same title converges onto the existing epic instead of duplicating it",
			"Where the tracker has sub-issues, children become sub-issues of the epic; a child that already has another parent is never moved and is linked through ## Related instead; other nesting errors are reported and retried next run",
		},
		Examples: []string{
			"specsync epic 'Q3 auth rework' --child my-change --child other-org/other-repo#42 --dry-run",
			"specsync epic 'Q3 auth rework' --child my-change",
		},
	}
}

func (cm *epicCmd) Flags(fs *flag.FlagSet) {
	cm.openspec, cm.storeFlag = addRootFlags(fs)
	cm.repo = fs.String("repo", "", "target repo for the epic issue, as owner/name (default: auto-detect from git remote)")
	fs.Var(&cm.children, "child", "a child to attach: local change slug, owner/repo#N, bare #N (resolved against --repo), or issue URL (repeatable)")
	cm.dryRun = fs.Bool("dry-run", false, "print what would happen without creating or editing any issue")
	cm.labels = fs.Bool("labels", false, "add the specsync label when the epic is created, and type:epic when the repo has no Epic issue type (off by default); a later run never adds or removes an existing epic's labels")
}

func (cm *epicCmd) Run(_ context.Context, args []string) error {
	cm.run(args)
	return nil
}

func (cm *epicCmd) run(args []string) {
	fs := flagSetFor(cm)
	openspec, storeFlag, repo, dryRun := cm.openspec, cm.storeFlag, cm.repo, cm.dryRun
	// The documented form puts the title first (`specsync epic "Title"
	// --child a --child b`), so flags must be accepted after it.
	positional, literal := parseInterspersed(fs, args)
	children := cm.children
	if stray := flagsInPositionals(fs, positional); len(stray) > 0 {
		fail(fmt.Errorf("epic: the title contains flag(s) %s — they reached specsync inside one argument and were not applied; pass each flag and value as separate arguments (in zsh, build them in an array: args+=(-child $s); specsync epic \"$title\" $args), or put the title after -- if those words belong in it",
			strings.Join(stray, ", ")))
	}

	title := strings.TrimSpace(strings.Join(append(positional, literal...), " "))
	if title == "" {
		fail(fmt.Errorf("epic: usage: specsync epic <title> [--repo owner/name] [--child <slug|owner/repo#N|url>]..."))
	}

	ctx := context.Background()

	// Resolve --repo: explicit flag → gh's own auto-detect, same convention
	// relate's --repo already uses.
	targetRepo := *repo
	if targetRepo == "" {
		if out, err := exec.CommandContext(ctx, "gh", "repo", "view", "--json", "nameWithOwner", "-q", ".nameWithOwner").CombinedOutput(); err == nil {
			targetRepo = strings.TrimSpace(string(out))
		}
	}

	abs := resolveRoot(fs, openspec, storeFlag).Dir

	epicProvider := makeProvider(targetRepo, *dryRun, "github", "")

	// providerCache avoids re-resolving (and re-shelling to gh) the same
	// repo's provider once per child.
	providerCache := map[string]specsync.WorkProvider{}
	childProviderFor := func(childRepo string) specsync.WorkProvider {
		if p, ok := providerCache[childRepo]; ok {
			return p
		}
		p := makeProvider(childRepo, *dryRun, "github", "")
		providerCache[childRepo] = p
		return p
	}

	res, err := specsync.Epic(ctx, specsync.EpicOptions{
		OpenSpecDir:      abs,
		Title:            title,
		Repo:             targetRepo,
		Children:         children,
		DryRun:           *dryRun,
		Labels:           *cm.labels,
		Kinds:            kindConfig(),
		EpicProvider:     epicProvider,
		ChildProviderFor: childProviderFor,
	})
	if res == nil {
		fail(err)
	}

	if *dryRun {
		fmt.Println("DRY RUN — no issues were created or edited")
		fmt.Println()
	}

	verb := "updated"
	if res.Created {
		verb = "created"
	}
	if res.Created && *dryRun {
		fmt.Printf("epic     %-8s no issue exists yet\n", "NEW")
	} else {
		fmt.Printf("epic     %-8s %s\n", verb, res.Ref.URL)
	}
	if res.Type != "" {
		fmt.Printf("  type     %s\n", res.Type)
	}
	if len(res.Labels) > 0 {
		fmt.Printf("  labels   %s\n", strings.Join(res.Labels, ", "))
	}
	for _, c := range res.Children {
		note := ""
		if c.Synced {
			note = " (synced)"
		}
		switch {
		case c.CannotCheck != "":
			note += " (cannot check: " + c.CannotCheck + ")"
		case c.SubIssue != "":
			note += " (sub-issue: " + c.SubIssue + ")"
		case c.Fallback != "":
			note += " (listed under Related instead: " + c.Fallback + ")"
		}
		fmt.Printf("  child  %s%s\n", c.Ref.URL, note)
	}
	if *dryRun {
		fmt.Println("specsync epic: " + res.Summary())
	}
	if err != nil {
		fail(err) // after the report, so what did get wired is shown
	}
	fmt.Printf("specsync epic: %d children wired\n", len(res.Children))
}
