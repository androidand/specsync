package specsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Budget is the advisory size limit for one branch. A zero field means no
// limit on that measure.
type Budget struct {
	Files   int
	Lines   int
	Commits int
}

// BudgetEnv names the environment variable that sets the budget.
const BudgetEnv = "SPECSYNC_BUDGET"

// DefaultBudget is conservative policy, not a claim about the right size.
var DefaultBudget = Budget{Files: 30, Lines: 1000, Commits: 30}

type budgetLayer struct{ files, lines, commits *int }

func parseBudgetLayer(s string) (budgetLayer, error) {
	var l budgetLayer
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		sep := "<="
		i := strings.Index(part, sep)
		if i < 0 {
			sep = "="
			i = strings.Index(part, sep)
		}
		if i < 0 {
			return l, fmt.Errorf("budget %q: want key=number or key<=number, for example files=15", part)
		}
		key := strings.TrimSpace(part[:i])
		val := strings.TrimSpace(part[i+len(sep):])
		n, err := strconv.Atoi(val)
		if err != nil || n < 0 {
			return l, fmt.Errorf("budget %q: %q is not a whole number", part, val)
		}
		var slot **int
		switch key {
		case "files":
			slot = &l.files
		case "lines":
			slot = &l.lines
		case "commits":
			slot = &l.commits
		default:
			return l, fmt.Errorf("budget %q: unknown measure %q (use files, lines or commits)", part, key)
		}
		if *slot != nil {
			return l, fmt.Errorf("budget %q: %s is given twice", s, key)
		}
		*slot = &n
	}
	return l, nil
}

// ParseBudget reads "files=15,lines=400,commits=30" or "files<=15". A measure
// that is not named stays 0, which also means no limit.
func ParseBudget(s string) (Budget, error) {
	l, err := parseBudgetLayer(s)
	if err != nil {
		return Budget{}, err
	}
	var b Budget
	apply(&b, l)
	return b, nil
}

func apply(b *Budget, l budgetLayer) {
	if l.files != nil {
		b.Files = *l.files
	}
	if l.lines != nil {
		b.Lines = *l.lines
	}
	if l.commits != nil {
		b.Commits = *l.commits
	}
}

// ResolveBudget layers the sources per measure: the flag, then the slice's
// budget line, then SPECSYNC_BUDGET, then DefaultBudget. A measure given as 0
// means no limit and overrides the layers below it.
func ResolveBudget(flagValue, sliceLine, env string) (Budget, error) {
	out := DefaultBudget
	for _, src := range []string{env, sliceLine, flagValue} {
		l, err := parseBudgetLayer(src)
		if err != nil {
			return Budget{}, err
		}
		apply(&out, l)
	}
	return out, nil
}

// Exceeded names each limit the size is over, for example "lines 1200 > 1000".
func (b Budget) Exceeded(s *BranchSize) []string {
	if s == nil {
		return nil
	}
	var out []string
	if b.Files > 0 && s.Files > b.Files {
		out = append(out, fmt.Sprintf("files %d > %d", s.Files, b.Files))
	}
	if lines := s.Additions + s.Deletions; b.Lines > 0 && lines > b.Lines {
		out = append(out, fmt.Sprintf("lines %d > %d", lines, b.Lines))
	}
	if b.Commits > 0 && s.Commits > b.Commits {
		out = append(out, fmt.Sprintf("commits %d > %d", s.Commits, b.Commits))
	}
	return out
}

var commitScope = regexp.MustCompile(`^[a-z]+\(([^()\s:]+)\)!?:`)

// CommitScopes returns the distinct conventional-commit scopes in subjects,
// sorted. Subjects without a well-formed scope contribute nothing.
func CommitScopes(subjects []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range subjects {
		if m := commitScope.FindStringSubmatch(s); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

// globRegexp turns an exclude glob into a regexp over slash paths: "*" stays
// within one directory, "**" crosses directories, and a trailing "/" means
// everything under that directory. A glob without a slash also matches the
// file name at any depth.
func globRegexp(g string) *regexp.Regexp {
	if strings.HasSuffix(g, "/") {
		g += "**"
	}
	if !strings.Contains(g, "/") {
		g = "**/" + g
	}
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(g); i++ {
		switch {
		case strings.HasPrefix(g[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(g[i:], "**"):
			b.WriteString(".*")
			i++
		case g[i] == '*':
			b.WriteString("[^/]*")
		case g[i] == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(g[i])))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}

func excluded(file string, res []*regexp.Regexp) bool {
	for _, re := range res {
		if re != nil && re.MatchString(file) {
			return true
		}
	}
	return false
}

// AnalyzeBranch measures head against its merge base with base using git
// alone, and lists the distinct commit scopes on the branch. Paths matching an
// exclude glob (on the full path or the file name) are left out of the counts.
func AnalyzeBranch(ctx context.Context, dir, base, head string, exclude []string) (*BranchSize, []string, error) {
	out, err := gitIn(ctx, dir, "rev-list", "--count", base+".."+head)
	if err != nil {
		return nil, nil, err
	}
	size := &BranchSize{}
	size.Commits, _ = strconv.Atoi(strings.TrimSpace(out))
	diff, err := gitIn(ctx, dir, "diff", "--numstat", "-z", "--no-renames", base+"..."+head)
	if err != nil {
		return nil, nil, err
	}
	var globs []*regexp.Regexp
	for _, g := range exclude {
		globs = append(globs, globRegexp(g))
	}
	for _, line := range strings.Split(diff, "\x00") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) < 3 || excluded(f[2], globs) {
			continue
		}
		size.Files++
		a, _ := strconv.Atoi(f[0])
		d, _ := strconv.Atoi(f[1])
		size.Additions += a
		size.Deletions += d
	}
	subjects, err := gitIn(ctx, dir, "log", "--format=%s", base+".."+head)
	if err != nil {
		return size, nil, nil
	}
	return size, CommitScopes(strings.Split(subjects, "\n")), nil
}

var sliceHeading = regexp.MustCompile(`(?m)^#{2,4}\s+Slice\b`)
var budgetLine = regexp.MustCompile(`(?m)^\s*(?:[-*]\s+)?budget:\s*(.+?)\s*$`)

func changeText(changeDir string) string {
	var b strings.Builder
	for _, f := range []string{"tasks.md", "proposal.md"} {
		if data, err := os.ReadFile(filepath.Join(changeDir, f)); err == nil {
			b.Write(data)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// HasSlices reports whether the change declares slices as `## Slice` headings
// in its tasks.md or proposal.md.
func HasSlices(changeDir string) bool {
	return sliceHeading.MatchString(changeText(changeDir))
}

// ChangeBudgetLine returns the change-level `budget:` line: the first one in
// tasks.md before its first slice heading, else in proposal.md. A budget inside
// a slice block belongs to that slice, never to the change.
func ChangeBudgetLine(changeDir string) string {
	for _, f := range []string{"tasks.md", "proposal.md"} {
		data, err := os.ReadFile(filepath.Join(changeDir, f))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if sliceHeading.MatchString(line) {
				break
			}
			if m := budgetLine.FindStringSubmatch(line); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

// BudgetLineForBranch returns the budget line that applies to a branch: the
// budget of the slice the branch is bound to, falling back to the change-level
// budget when that slice declares none or the branch is bound to no slice.
func BudgetLineForBranch(changeDir, branch string) string {
	if s := sliceForBranch(changeDir, branch); s != nil && s.Budget != "" {
		return s.Budget
	}
	return ChangeBudgetLine(changeDir)
}

// ErrStaleOriginHead is DefaultBase's error when origin/HEAD names a branch
// that does not exist and the remote could not say which one is the default.
var ErrStaleOriginHead = errors.New("origin/HEAD is stale")

// DefaultBase resolves the branch work is measured against: origin/HEAD. A
// stale origin/HEAD, naming a branch that does not exist, is not trusted: the
// remote is asked for its default branch instead, with a note. The remote's
// answer is kept per repository for the rest of the run, so it is asked, and
// the note printed, at most once.
func DefaultBase(ctx context.Context, dir string) (string, error) {
	out, err := gitIn(ctx, dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	local := strings.TrimSpace(out)
	if err != nil || local == "" {
		return "", fmt.Errorf("origin/HEAD is not set")
	}
	if _, err := gitIn(ctx, dir, "rev-parse", "--verify", "--quiet", "refs/remotes/"+local); err == nil {
		return local, nil
	}
	common := gitCommonDir(dir)
	if common == "" {
		return remoteDefault(ctx, dir, local)
	}
	key := common + "\x00" + local
	if v, ok := remoteDefaults.Load(key); ok {
		r := v.(defaultBaseResult)
		return r.base, r.err
	}
	base, err := remoteDefault(ctx, dir, local)
	v, _ := remoteDefaults.LoadOrStore(key, defaultBaseResult{base, err})
	r := v.(defaultBaseResult)
	return r.base, r.err
}

type defaultBaseResult struct {
	base string
	err  error
}

var remoteDefaults sync.Map // git common dir + stale origin/HEAD → defaultBaseResult

// remoteDefault asks the remote for its default branch in place of the stale
// local origin/HEAD.
func remoteDefault(ctx context.Context, dir, local string) (string, error) {
	ls, err := gitRemote(ctx, dir, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return "", fmt.Errorf("%w: it points at %s, which does not exist, and the remote could not be asked (%v)", ErrStaleOriginHead, local, err)
	}
	for _, line := range strings.Split(ls, "\n") {
		if ref, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok && len(strings.Fields(ref)) > 0 {
			base := "origin/" + strings.Fields(ref)[0]
			fmt.Fprintf(os.Stderr, "specsync: the local origin/HEAD points at %s, which the remote no longer has; using %s (git remote set-head origin -a fixes the pointer)\n", local, base)
			return base, nil
		}
	}
	return "", fmt.Errorf("%w: it points at %s, which does not exist, and the remote names no default branch", ErrStaleOriginHead, local)
}

// remoteTimeout bounds a git command that talks to the remote.
const remoteTimeout = 60 * time.Second

// gitRemote runs a git command that talks to the remote: it never prompts for
// credentials and gives up after remoteTimeout, also when a child (ssh) keeps
// its output open.
func gitRemote(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), remoteEnv(ctx, dir)...)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	if err != nil {
		reason := err.Error()
		if ee, ok := err.(*exec.ExitError); ok && len(bytes.TrimSpace(ee.Stderr)) > 0 {
			reason = strings.TrimSpace(string(ee.Stderr))
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), reason)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// remoteEnv is the environment for a remote git call: no prompts, and ssh in
// batch mode unless the user configured their own ssh command
// ($GIT_SSH_COMMAND, $GIT_SSH or core.sshCommand), which is left alone.
func remoteEnv(ctx context.Context, dir string) []string {
	env := []string{"LC_ALL=C", "GIT_TERMINAL_PROMPT=0"}
	if os.Getenv("GIT_SSH_COMMAND") != "" || os.Getenv("GIT_SSH") != "" {
		return env
	}
	if out, err := gitIn(ctx, dir, "config", "core.sshCommand"); err == nil && strings.TrimSpace(out) != "" {
		return env
	}
	return append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
}

// fetchOrigin fetches origin, pruning branches it no longer has, so a new
// branch starts from the remote's current default branch. A repository without
// origin is left alone; a failed fetch is a warning, not an error.
func fetchOrigin(ctx context.Context, dir string) {
	if _, err := gitIn(ctx, dir, "remote", "get-url", "origin"); err != nil {
		return
	}
	if _, err := gitRemote(ctx, dir, "fetch", "--quiet", "--prune", "origin"); err != nil {
		fmt.Fprintf(os.Stderr, "specsync: could not fetch origin (%v); basing on the last fetched state\n", err)
	}
}
