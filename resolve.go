package specsync

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Resolution is everything that belongs to one identifier: the issues, pull
// requests, OpenSpec changes and local worktrees, joined from GitHub and disk.
type Resolution struct {
	Query     string             `json:"query"`
	Kind      string             `json:"kind"` // issue, pr, number, branch, worktree, change or text
	Repo      string             `json:"repo,omitempty"`
	Issues    []ResolvedItem     `json:"issues"`
	PRs       []ResolvedItem     `json:"prs"`
	Changes   []string           `json:"changes"`
	Worktrees []ResolvedWorktree `json:"worktrees"`
	// Status says what could not be read, such as GitHub being unreachable.
	Status []string `json:"status,omitempty"`
}

// ResolvedItem is one issue or pull request.
type ResolvedItem struct {
	Number int    `json:"number"`
	Title  string `json:"title,omitempty"`
	State  string `json:"state,omitempty"` // open, closed or merged
	URL    string `json:"url,omitempty"`
	Branch string `json:"branch,omitempty"` // a pull request's head branch
}

// ResolvedWorktree is one local checkout of the repository. PR is the pull
// request it is for: the one its branch heads, or the one its review branch
// names.
type ResolvedWorktree struct {
	Path   string `json:"path"`
	Branch string `json:"branch,omitempty"`
	PR     int    `json:"pr,omitempty"`
}

// ResolveOptions says where to look. Dir is any folder of the repository.
type ResolveOptions struct {
	Dir     string
	Offline bool // skip GitHub: local facts only

	run          func(ctx context.Context, args ...string) (string, error)
	worktreeList func(ctx context.Context, dir string) (string, error)
}

var (
	refURLRE       = regexp.MustCompile(`^https?://github\.com/([^/\s]+/[^/\s]+)/(issues|pull)/(\d+)`)
	refRepoRE      = regexp.MustCompile(`^([\w.-]+/[\w.-]+)#(\d+)$`)
	refNumberRE    = regexp.MustCompile(`^#?(\d+)$`)
	reviewBranchRE = regexp.MustCompile(`(?:^|/)review-(\d+)(?:-|$)`)
)

type resolver struct {
	ctx      context.Context
	opts     ResolveOptions
	res      *Resolution
	main     string
	entries  []worktreeEntry
	links    map[string]string
	def      string
	numbers  map[int]bool
	branches map[string]bool
	changes  map[string]bool
	prs      map[int]bool
	issues   map[int]bool
	trees    map[string]bool
}

// Resolve answers "what is this?" for a PR or issue number or URL,
// owner/repo#N, a branch, a worktree path, an OpenSpec change slug or a title
// fragment, and returns the issue, pull requests, change and worktrees that
// belong together. A failed GitHub read narrows the answer and is noted in
// Status; it is never an error.
func Resolve(ctx context.Context, query string, opts ResolveOptions) *Resolution {
	if opts.run == nil {
		opts.run = runGH
	}
	if opts.worktreeList == nil {
		opts.worktreeList = gitWorktreeListReal
	}
	r := &resolver{ctx: ctx, opts: opts, res: &Resolution{Query: query},
		numbers: map[int]bool{}, branches: map[string]bool{}, changes: map[string]bool{},
		prs: map[int]bool{}, issues: map[int]bool{}, trees: map[string]bool{}}
	if opts.Dir != "" {
		r.main = mainCheckout(opts.Dir)
		r.entries, _ = listWorktrees(ctx, opts.worktreeList, opts.Dir)
		r.links = BranchChangeLinks(ctx, opts.Dir)
		r.def = DefaultBranchName(ctx, opts.Dir)
		if origin, err := gitRemoteOriginReal(ctx, opts.Dir); err == nil {
			r.res.Repo = origin
		}
	}
	r.classify(strings.TrimSpace(query))
	r.finish()
	return r.res
}

func (r *resolver) classify(q string) {
	if m := refURLRE.FindStringSubmatch(q); m != nil {
		r.otherRepo(m[1])
		n, _ := strconv.Atoi(m[3])
		r.res.Kind = r.number(n, map[string]string{"issues": "issue", "pull": "pr"}[m[2]])
		return
	}
	if m := refRepoRE.FindStringSubmatch(q); m != nil {
		r.otherRepo(m[1])
		n, _ := strconv.Atoi(m[2])
		r.res.Kind = r.number(n, "")
		return
	}
	if m := refNumberRE.FindStringSubmatch(q); m != nil {
		n, _ := strconv.Atoi(m[1])
		r.res.Kind = r.number(n, "")
		return
	}
	if e := r.worktreeAt(q); e != nil {
		r.res.Kind = "worktree"
		r.worktree(*e)
		if e.branch != "" {
			r.branch(e.branch, true)
		}
		return
	}
	if r.isBranch(q) {
		r.res.Kind = "branch"
		r.branch(q, true)
		return
	}
	if r.changeDir(q) != "" {
		r.res.Kind = "change"
		r.change(q)
		return
	}
	r.res.Kind = "text"
	r.text(q)
}

// otherRepo switches GitHub lookups to repo and drops the local checkout when
// it is a clone of another repository.
func (r *resolver) otherRepo(repo string) {
	if !strings.EqualFold(repo, r.res.Repo) {
		r.res.Repo, r.main, r.entries = repo, "", nil
	}
}

// number expands an issue or pull request number; kind is "issue", "pr" or ""
// when the number alone cannot tell. It returns the kind, "number" if unknown.
func (r *resolver) number(n int, kind string) string {
	if r.numbers[n] {
		return kind
	}
	r.numbers[n] = true
	if !r.opts.Offline && r.res.Repo != "" {
		if got, ok := r.lookupNumber(n); ok {
			kind = got
		}
	}
	for _, e := range r.entries {
		if kind != "pr" && issueOf(e.branch) == n {
			r.worktree(e)
			r.branch(e.branch, true)
		}
		if kind != "issue" && reviewOf(e.branch) == n {
			r.worktree(e)
		}
	}
	if kind == "issue" {
		r.issueChanges(n)
	}
	if kind == "" {
		return "number"
	}
	return kind
}

const numberQuery = `query($o:String!,$r:String!,$n:Int!){repository(owner:$o,name:$r){issueOrPullRequest(number:$n){` +
	`__typename ... on Issue{number title state url closedByPullRequestsReferences(first:20,includeClosedPrs:true){nodes{number title state url headRefName}}}` +
	` ... on PullRequest{number title state url headRefName closingIssuesReferences(first:20){nodes{number title state url}}}}}}`

type ghNode struct {
	Typename    string `json:"__typename"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	State       string `json:"state"`
	URL         string `json:"url"`
	HeadRefName string `json:"headRefName"`
}

func (n ghNode) item() ResolvedItem {
	return ResolvedItem{Number: n.Number, Title: n.Title, State: strings.ToLower(n.State), URL: n.URL, Branch: n.HeadRefName}
}

// lookupNumber asks GitHub what n is and records it with what it links to.
func (r *resolver) lookupNumber(n int) (string, bool) {
	owner, name, _ := strings.Cut(r.res.Repo, "/")
	out, err := r.opts.run(r.ctx, "api", "graphql", "-f", "query="+numberQuery, "-F", "o="+owner, "-F", "r="+name, "-F", "n="+strconv.Itoa(n))
	if err != nil {
		r.note("github: " + errReason(err))
		return "", false
	}
	var resp struct {
		Data struct {
			Repository struct {
				Item *struct {
					ghNode
					ClosedBy struct{ Nodes []ghNode } `json:"closedByPullRequestsReferences"`
					Closing  struct{ Nodes []ghNode } `json:"closingIssuesReferences"`
				} `json:"issueOrPullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(out), &resp) != nil || resp.Data.Repository.Item == nil {
		return "", false
	}
	it := resp.Data.Repository.Item
	if it.Typename == "PullRequest" {
		r.pr(it.item())
		for _, iss := range it.Closing.Nodes {
			r.issue(iss.item())
		}
		return "pr", true
	}
	r.issue(it.item())
	for _, pr := range it.ClosedBy.Nodes {
		r.pr(pr.item())
	}
	return "issue", true
}

func (r *resolver) pr(it ResolvedItem) {
	if r.prs[it.Number] || !r.sameRepo(it.URL) {
		return
	}
	r.prs[it.Number] = true
	r.res.PRs = append(r.res.PRs, it)
	if it.Branch != "" {
		r.branch(it.Branch, false)
	}
	for _, e := range r.entries {
		if reviewOf(e.branch) == it.Number {
			r.worktree(e)
		}
	}
}

func (r *resolver) issue(it ResolvedItem) {
	if r.issues[it.Number] || !r.sameRepo(it.URL) {
		return
	}
	r.issues[it.Number] = true
	r.res.Issues = append(r.res.Issues, it)
	for _, e := range r.entries {
		if issueOf(e.branch) == it.Number {
			r.worktree(e)
			r.branch(e.branch, true)
		}
	}
	r.issueChanges(it.Number)
}

// sameRepo keeps out issues and pull requests of other repositories that GitHub links to.
func (r *resolver) sameRepo(url string) bool {
	return url == "" || strings.HasPrefix(strings.ToLower(url), strings.ToLower("https://github.com/"+r.res.Repo+"/"))
}

// branch expands a branch: its worktree, the change it names, the issue in
// its name, the PR it reviews and, with lookup, the pull requests it heads.
func (r *resolver) branch(b string, lookup bool) {
	if b == "" || r.branches[b] {
		return
	}
	r.branches[b] = true
	for _, e := range r.entries {
		if e.branch == b {
			r.worktree(e)
		}
	}
	if n := reviewOf(b); n > 0 {
		r.number(n, "pr")
	}
	if n := issueOf(b); n > 0 {
		r.number(n, "issue")
	}
	if lookup && !r.opts.Offline && r.res.Repo != "" {
		out, err := r.opts.run(r.ctx, "pr", "list", "--repo", r.res.Repo, "--head", b, "--state", "all",
			"--json", "number,title,state,url,headRefName,isCrossRepository,closingIssuesReferences")
		if err != nil {
			r.note("github: " + errReason(err))
			return
		}
		var prs []struct {
			ghNode
			Fork    bool     `json:"isCrossRepository"`
			Closing []ghNode `json:"closingIssuesReferences"`
		}
		_ = json.Unmarshal([]byte(out), &prs)
		for _, p := range prs {
			if p.Fork {
				continue
			}
			r.pr(p.item())
			for _, iss := range p.Closing {
				r.number(iss.Number, "issue")
			}
		}
	}
}

func (r *resolver) worktree(e worktreeEntry) {
	if r.trees[e.path] {
		return
	}
	r.trees[e.path] = true
	r.res.Worktrees = append(r.res.Worktrees, ResolvedWorktree{Path: e.path, Branch: e.branch})
	if c := r.links[e.branch]; c != "" {
		r.change(c)
	} else if c := ChangeForBranch(filepath.Join(e.path, "openspec"), e.branch, r.def); c != "" {
		r.change(c)
	}
}

func (r *resolver) change(slug string) {
	if r.changes[slug] {
		return
	}
	r.changes[slug] = true
	r.res.Changes = append(r.res.Changes, slug)
	if dir := r.changeDir(slug); dir != "" {
		if n := r.changeIssue(dir); n > 0 {
			r.number(n, "issue")
		}
	}
	if b, p, ok := matchWorktree(r.entries, slug); ok {
		r.worktree(worktreeEntry{path: p, branch: b})
		r.branch(b, true)
	}
}

// issueChanges adds the changes whose tracker issue is n.
func (r *resolver) issueChanges(n int) {
	for _, dir := range r.openspecDirs() {
		names, _ := os.ReadDir(filepath.Join(dir, "changes"))
		for _, d := range names {
			if !d.IsDir() || d.Name() == "archive" {
				continue
			}
			if r.changeIssue(filepath.Join(dir, "changes", d.Name())) == n {
				r.change(d.Name())
			}
		}
	}
}

// changeIssue is the number of the change's tracker issue when it is in this repository, else 0.
func (r *resolver) changeIssue(changeDir string) int {
	refs, err := LoadRefs(changeDir)
	if err != nil {
		return 0
	}
	key, ref := firstRef(refs)
	if repo := repoFromKey(key); repo != "" && !strings.EqualFold(repo, r.res.Repo) {
		return 0
	}
	n, _ := strconv.Atoi(ref.ID)
	return n
}

func (r *resolver) text(q string) {
	words := strings.Fields(strings.ToLower(q))
	hasAll := func(s string) bool {
		s = strings.ToLower(s)
		for _, w := range words {
			if !strings.Contains(s, w) {
				return false
			}
		}
		return len(words) > 0
	}
	for _, dir := range r.openspecDirs() {
		names, _ := os.ReadDir(filepath.Join(dir, "changes"))
		for _, d := range names {
			if d.IsDir() && d.Name() != "archive" && hasAll(d.Name()) {
				r.change(d.Name())
			}
		}
	}
	for _, e := range r.entries {
		if e.branch != "" && hasAll(e.branch) {
			r.worktree(e)
		}
	}
	if r.opts.Offline || r.res.Repo == "" {
		return
	}
	for _, what := range []string{"issue", "pr"} {
		fields := "number,title,state,url"
		if what == "pr" {
			fields += ",headRefName"
		}
		out, err := r.opts.run(r.ctx, what, "list", "--repo", r.res.Repo, "--search", q, "--state", "all", "--limit", "10", "--json", fields)
		if err != nil {
			r.note("github: " + errReason(err))
			return
		}
		var found []ghNode
		_ = json.Unmarshal([]byte(out), &found)
		for _, f := range found {
			if what == "pr" && !r.prs[f.Number] {
				r.prs[f.Number] = true
				r.res.PRs = append(r.res.PRs, f.item())
			} else if what == "issue" && !r.issues[f.Number] {
				r.issues[f.Number] = true
				r.res.Issues = append(r.res.Issues, f.item())
			}
		}
	}
}

// worktreeAt is the worktree holding path q, the deepest when nested.
func (r *resolver) worktreeAt(q string) *worktreeEntry {
	if !filepath.IsAbs(q) && r.opts.Dir != "" {
		q = filepath.Join(r.opts.Dir, q)
	}
	if _, err := os.Stat(q); err != nil {
		return nil
	}
	abs, _ := filepath.Abs(q)
	abs = resolved(abs)
	var best *worktreeEntry
	for i, e := range r.entries {
		p := resolved(e.path)
		if (abs == p || strings.HasPrefix(abs, p+string(filepath.Separator))) && (best == nil || len(p) > len(resolved(best.path))) {
			best = &r.entries[i]
		}
	}
	return best
}

func (r *resolver) isBranch(q string) bool {
	for _, e := range r.entries {
		if e.branch == q {
			return true
		}
	}
	if r.opts.Dir == "" {
		return false
	}
	_, err := gitIn(r.ctx, r.opts.Dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+q)
	return err == nil
}

func (r *resolver) changeDir(slug string) string {
	for _, dir := range r.openspecDirs() {
		if isActiveChange(dir, slug) {
			return filepath.Join(dir, "changes", slug)
		}
	}
	return ""
}

// openspecDirs are the openspec/ folders of the main checkout and every worktree.
func (r *resolver) openspecDirs() []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range append([]string{r.main}, entryPaths(r.entries)...) {
		d := filepath.Join(p, "openspec")
		if p == "" || seen[d] {
			continue
		}
		seen[d] = true
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

func entryPaths(es []worktreeEntry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.path
	}
	return out
}

func (r *resolver) note(s string) {
	for _, x := range r.res.Status {
		if x == s {
			return
		}
	}
	r.res.Status = append(r.res.Status, s)
}

func (r *resolver) finish() {
	res := r.res
	sort.Slice(res.Issues, func(i, j int) bool { return res.Issues[i].Number < res.Issues[j].Number })
	// Open pull requests first, then newest: the first is the one a caller acts on.
	sort.SliceStable(res.PRs, func(i, j int) bool {
		if (res.PRs[i].State == "open") != (res.PRs[j].State == "open") {
			return res.PRs[i].State == "open"
		}
		return res.PRs[i].Number > res.PRs[j].Number
	})
	sort.Strings(res.Changes)
	sort.Slice(res.Worktrees, func(i, j int) bool { return res.Worktrees[i].Path < res.Worktrees[j].Path })
	// A worktree is for the PR its branch heads; only a branch that heads none is for the PR it reviews.
	for i, w := range res.Worktrees {
		for _, p := range res.PRs {
			if p.Branch == w.Branch && w.PR == 0 {
				w.PR = p.Number
			}
		}
		for _, p := range res.PRs {
			if w.PR == 0 && p.Number == reviewOf(w.Branch) {
				w.PR = p.Number
			}
		}
		res.Worktrees[i] = w
	}
	for _, s := range []*[]ResolvedItem{&res.Issues, &res.PRs} {
		if *s == nil {
			*s = []ResolvedItem{}
		}
	}
	if res.Changes == nil {
		res.Changes = []string{}
	}
	if res.Worktrees == nil {
		res.Worktrees = []ResolvedWorktree{}
	}
}

// issueOf is the issue number a branch names as <type>/<n>-<slug>, or 0.
func issueOf(branch string) int {
	if m := issueInBranch.FindStringSubmatch(branch); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// reviewOf is the pull request a review branch (<type>/review-<n>-<slug>) is for, or 0.
func reviewOf(branch string) int {
	if m := reviewBranchRE.FindStringSubmatch(branch); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}
