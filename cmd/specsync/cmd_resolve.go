package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	specsync "github.com/androidand/specsync"
)

type resolveCmd struct {
	dir     *string
	asJSON  *bool
	offline *bool
}

func init() { Register(&resolveCmd{}) }

func (*resolveCmd) Spec() Spec {
	return Spec{
		Name:     "resolve",
		Group:    GroupOverview,
		Summary:  "Find the issue, pull requests, change and worktrees any identifier belongs to.",
		Intents:  []string{"which PR is this", "where is the worktree for", "what belongs to this issue"},
		Workflow: AgentCommandWorkflow{Position: "any", RelatedAfter: []string{"status", "scan"}},
		Safety:   []string{"Read-only: runs git and gh reads, changes nothing"},
		Examples: []string{
			"specsync resolve 42",
			"specsync resolve https://github.com/owner/repo/pull/42 -json",
			"specsync resolve chore/review-42-add-inbox",
			"specsync resolve -offline add-inbox",
		},
	}
}

func (cm *resolveCmd) Flags(fs *flag.FlagSet) {
	cm.dir = fs.String("dir", ".", "any folder of the repository to look in")
	cm.asJSON = fs.Bool("json", false, "output as JSON")
	cm.offline = fs.Bool("offline", false, "skip GitHub: local branches, worktrees and changes only")
}

func (cm *resolveCmd) Run(_ context.Context, args []string) error {
	fs := flagSetFor(cm)
	if err := fs.Parse(args); err != nil {
		fail(err)
	}
	checkArgs(fs, args, 1)
	if fs.NArg() != 1 {
		fail(fmt.Errorf("resolve: give one identifier: a PR or issue number or URL, owner/repo#N, a branch, a worktree path, a change slug or words of a title"))
	}
	dir, err := filepath.Abs(*cm.dir)
	if err != nil {
		fail(err)
	}
	r := specsync.Resolve(context.Background(), fs.Arg(0), specsync.ResolveOptions{Dir: dir, Offline: *cm.offline})
	if *cm.asJSON {
		emitJSON(r)
		return nil
	}
	fmt.Printf("%s (%s%s)\n", r.Query, r.Kind, map[bool]string{true: ", " + r.Repo}[r.Repo != ""])
	for _, i := range r.Issues {
		fmt.Printf("  issue     #%d %s  %s  %s\n", i.Number, i.State, i.Title, i.URL)
	}
	for _, p := range r.PRs {
		fmt.Printf("  pr        #%d %s  %s  %s  %s\n", p.Number, p.State, p.Branch, p.Title, p.URL)
	}
	for _, c := range r.Changes {
		fmt.Printf("  change    %s\n", c)
	}
	for _, w := range r.Worktrees {
		fmt.Printf("  worktree  %s  %s\n", w.Path, w.Branch)
	}
	if len(r.Issues)+len(r.PRs)+len(r.Changes)+len(r.Worktrees) == 0 {
		fmt.Println("  nothing found")
	}
	for _, s := range r.Status {
		fmt.Fprintln(os.Stderr, "specsync resolve:", s)
	}
	return nil
}
