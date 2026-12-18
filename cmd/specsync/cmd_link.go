package main

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/androidand/specsync"
)

// linkCmd writes links.md for each change (recording the other's issue URL) and
// then syncs each spec so the "## Related" section appears in both GitHub issues.
// Issue references (#N, owner/repo#N, URL) are also accepted — they are linked
// directly without requiring a local spec.
//
// Usage: specsync link [flags] <change1> <change2> [<change3>...]
type linkCmd struct {
	openspec  *string
	storeFlag *string
	dryRun    *bool
	repo      *string
	blockedBy *string
	blocks    *string
	related   *string
}

func init() { Register(&linkCmd{}) }

func (*linkCmd) Spec() Spec {
	return Spec{
		Name:     "link",
		Group:    GroupPlan,
		Summary:  "Cross-link two or more OpenSpec changes.",
		Mutates:  true,
		Workflow: AgentCommandWorkflow{Position: "plan", RelatedBefore: []string{"scan", "changes"}, RelatedAfter: []string{"sync"}},
		Safety: []string{
			"At least 2 changes required, or one issue with -blocked-by, -blocks or -related",
			"-blocked-by / -blocks set the native dependency; an existing one is reported, not an error",
			"Use -dry-run to preview",
			"Links are append-only (existing links not removed)",
		},
		Examples: []string{
			"specsync link my-change other-change -dry-run",
			"specsync link my-change other-change",
			"specsync link change-a change-b change-c",
			"specsync link acme/app#12 -blocked-by acme/api#34 -dry-run",
			"specsync link acme/app#12 -related acme/api#34",
		},
	}
}

func (cm *linkCmd) Flags(fs *flag.FlagSet) {
	cm.openspec, cm.storeFlag = addRootFlags(fs)
	cm.dryRun = fs.Bool("dry-run", false, "show what would change without writing files or calling GitHub")
	cm.repo = fs.String("repo", "", "repo (owner/name) for bare issue refs")
	cm.blockedBy = fs.String("blocked-by", "", "set the first issue as blocked by this issue (native dependency; no change needed)")
	cm.blocks = fs.String("blocks", "", "set the first issue as blocking this issue (native dependency; no change needed)")
	cm.related = fs.String("related", "", "relate the first issue to this issue (## Related in both; no change needed)")
}

func (cm *linkCmd) Run(_ context.Context, args []string) error {
	cm.run(args)
	return nil
}

func (cm *linkCmd) run(args []string) {
	fs := flagSetFor(cm)
	openspec, storeFlag, dryRun, repo := cm.openspec, cm.storeFlag, cm.dryRun, cm.repo
	args = hoistFlags(fs, args)
	_ = fs.Parse(args)
	checkArgs(fs, args, -1)

	args = fs.Args()
	if *cm.blockedBy != "" || *cm.blocks != "" || *cm.related != "" {
		cm.linkIssues(fs, args)
		return
	}
	if len(args) < 2 {
		fail(fmt.Errorf("link: at least 2 arguments required\nusage: specsync link <change1> <change2> [<change3>...]"))
	}

	abs := resolveRoot(fs, openspec, storeFlag).Dir

	result, err := specsync.Link(context.Background(), specsync.LinkOptions{
		OpenSpecDir: abs,
		Args:        args,
		Repo:        *repo,
		DryRun:      *dryRun,
	})
	if err != nil {
		fail(err)
	}

	if *dryRun {
		fmt.Println("DRY RUN — no files or GitHub calls will be modified")
		fmt.Println()
		for i, p := range result.Pairs {
			fmt.Printf("  %s/links.md would contain:\n", p.Slug)
			for j, other := range result.Pairs {
				if j != i {
					fmt.Printf("    - %s\n", other.Ref.URL)
				}
			}
			for _, lr := range result.Refs {
				fmt.Printf("    - %s\n", lr.Ref.URL)
			}
			// Render the Related section preview by loading the change and
			// injecting the would-be links directly, bypassing disk.
			c, err := specsync.LoadChange(p.Dir, false, abs)
			if err == nil && c != nil {
				c.Links = nil
				for j, other := range result.Pairs {
					if j != i {
						c.Links = append(c.Links, other.Ref)
					}
				}
				for _, lr := range result.Refs {
					c.Links = append(c.Links, lr.Ref)
				}
				item := specsync.WorkItemFor(*c, false)
				if idx := strings.Index(item.Body, "\n\n## Related\n\n"); idx >= 0 {
					fmt.Printf("\n  Related section in %s issue:\n", p.Slug)
					for _, line := range strings.Split(item.Body[idx+2:], "\n") {
						fmt.Println("    " + line)
					}
				}
			}
			fmt.Println()
		}
		// Reference path: show what each issue would be edited to contain.
		for _, lr := range result.Refs {
			var others []specsync.Ref
			for _, p := range result.Pairs {
				others = append(others, p.Ref)
			}
			for _, other := range result.Refs {
				if other.ID != lr.ID || other.Repo != lr.Repo {
					others = append(others, other.Ref)
				}
			}
			relatedBody := specsync.AddRelatedSection("(existing issue body)", others)
			fmt.Printf("  %s would be edited:\n", lr.Ref.URL)
			fmt.Printf("    ## Related section (entries already there are kept; these are added unless listed):\n")
			for _, line := range strings.Split(relatedBody, "\n") {
				if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "## Related") {
					fmt.Println("      " + line)
				}
			}
			fmt.Println()
		}

		fmt.Printf("specsync link: would cross-link %d specs and %d issue refs\n", len(result.Pairs), len(result.Refs))
		return
	}

	// Real run: sync each spec with the provider matching its repo.
	for _, p := range result.Pairs {
		provider := makeProvider(p.Repo, false, "github", "")
		_, err := specsync.Sync(context.Background(), specsync.Options{
			OpenSpecDir: abs,
			Provider:    provider,
			Slug:        p.Slug,
		})
		if err != nil {
			fail(fmt.Errorf("sync %s after link: %w", p.Slug, err))
		}
		fmt.Printf("  linked  %s  <->  %s\n", p.Slug, p.Ref.URL)
	}

	// Reference path: fetch each issue, upsert "## Related", push edited body.
	for _, lr := range result.Refs {
		// Collect "other" refs (all refs except this one).
		var others []specsync.Ref
		for _, p := range result.Pairs {
			others = append(others, p.Ref)
		}
		for _, other := range result.Refs {
			if other.ID != lr.ID || other.Repo != lr.Repo {
				others = append(others, other.Ref)
			}
		}

		provider := makeProvider(lr.Repo, false, "github", "")
		if _, err := specsync.PushRelatedEdit(context.Background(), provider, lr.Ref, "", others); err != nil {
			fail(fmt.Errorf("push edited body for %s: %w", lr.Ref.URL, err))
		}
		fmt.Printf("  linked  %s\n", lr.Ref.URL)
	}

	fmt.Printf("specsync link: %d specs and %d refs cross-linked\n", len(result.Pairs), len(result.Refs))
}

// hoistFlags moves flag tokens ahead of positional arguments, so
// `link a#1 -blocked-by b#2` parses the way it reads.
func hoistFlags(fs *flag.FlagSet, args []string) []string {
	boolFlag := map[string]bool{}
	fs.VisitAll(func(f *flag.Flag) {
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			boolFlag[f.Name] = true
		}
	})
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if strings.Contains(name, "=") || boolFlag[name] || i+1 >= len(args) {
			continue
		}
		i++
		flags = append(flags, args[i])
	}
	return append(flags, pos...)
}

// linkIssues sets native edges between two tracker issues, with no change.
func (cm *linkCmd) linkIssues(fs *flag.FlagSet, args []string) {
	if len(args) != 1 {
		fail(fmt.Errorf("link: -blocked-by, -blocks and -related take exactly one issue as the first argument\nusage: specsync link <issue> -blocked-by <issue>"))
	}
	abs := resolveRoot(fs, cm.openspec, cm.storeFlag).Dir
	resolve := func(arg string) specsync.Ref {
		ref, err := specsync.ResolveLinkRef(abs, *cm.repo, arg)
		if err != nil {
			fail(err)
		}
		return ref
	}
	subject := resolve(args[0])
	opts := specsync.IssueLinkOptions{
		DryRun: *cm.dryRun,
		Deps: func(repo string) specsync.IssueDeps {
			p, _ := makeProvider(repo, false, "github", "").(*specsync.GitHubProvider)
			if p == nil {
				return nil
			}
			return p
		},
		Provider: func(repo string) specsync.WorkProvider { return makeProvider(repo, false, "github", "") },
	}
	if *cm.dryRun {
		fmt.Println("DRY RUN — no issues will be modified")
	}
	for _, step := range []struct {
		kind specsync.IssueLinkKind
		arg  string
	}{{specsync.LinkBlockedBy, *cm.blockedBy}, {specsync.LinkBlocks, *cm.blocks}, {specsync.LinkRelated, *cm.related}} {
		if step.arg == "" {
			continue
		}
		other := resolve(step.arg)
		out, err := specsync.LinkIssues(context.Background(), opts, subject, step.kind, other)
		if err != nil {
			fail(err)
		}
		verb := "linked"
		switch {
		case out.Already:
			verb = "already linked"
		case *cm.dryRun:
			verb = "would link"
		}
		fmt.Printf("  %s  %s %s %s\n", verb, specsyncKey(subject), step.kind, specsyncKey(other))
	}
}

func specsyncKey(r specsync.Ref) string {
	return strings.TrimPrefix(r.Provider, "github:") + "#" + r.ID
}
