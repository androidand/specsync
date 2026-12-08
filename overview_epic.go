package specsync

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// epicChecklistEntry matches a checklist line naming an issue: owner/repo#N, a
// GitHub issue URL, or a bare #N in the epic's own repository.
var epicChecklistEntry = regexp.MustCompile(`^\s*[-*]\s+\[[ xX]\]\s+(?:https://github\.com/([\w.-]+/[\w.-]+)/issues/(\d+)|([\w.-]+/[\w.-]+)?#(\d+))\b`)

// resolveEpicRef reads an -epic value as a tracker issue: a GitHub issue URL or
// owner/repo#N. A bare #N names no repository, so it resolves to nil.
func resolveEpicRef(s string) *Ref {
	s = strings.TrimSpace(s)
	if reBareIssue.MatchString(s) {
		return nil
	}
	if e, err := classifyArg(s, "", ""); err == nil && e.kind == kindIssueRef && repoFromKey(e.ref.Provider) != "" {
		return &e.ref
	}
	return nil
}

// checklistChildren returns the issues the checklist of an epic's body names,
// outside fenced code blocks, as refs; a bare #N is in the epic's repository.
func checklistChildren(body string, epic Ref) []Ref {
	var out []Ref
	fenced := false
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		m := epicChecklistEntry.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		repo, id := m[1], m[2]
		if repo == "" {
			repo, id = m[3], m[4]
			if repo == "" {
				repo = repoFromKey(epic.Provider)
			}
		}
		out = append(out, Ref{Provider: "github:" + repo, ID: id, URL: "https://github.com/" + repo + "/issues/" + id})
	}
	return out
}

// NoSubIssuesNote starts the status line said when the tracker's schema has
// no sub-issues: a fact about the tracker, so it does not make a result
// incomplete.
const NoSubIssuesNote = "no sub-issues on this tracker: "

// epicChildren reads the children an epic names on the tracker: its native
// sub-issues, then the issues on its body's checklist for children that
// cannot be sub-issues, deduped by repository and number. err is set only when
// the sub-issues cannot be read; a tracker without sub-issues only has the
// checklist. When the body cannot be read the checklist is
// skipped; a checklist issue that cannot be read keeps a row with no state.
// Either is said in the returned status.
func epicChildren(ctx context.Context, run func(context.Context, ...string) (string, error), epic Ref) ([]SubIssue, []string, error) {
	gh := NewGitHubProviderFuncWithRepo(repoFromKey(epic.Provider), run)
	subs, status, err := gh.SubIssues(ctx, epic)
	if IsMissingField(err) {
		subs, status, err = nil, []string{NoSubIssuesNote + "listed the checklist of " + refKey(epic) + " only"}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	item, err := gh.Get(ctx, epic.ID)
	if err != nil {
		return subs, append(status, "checklist of "+refKey(epic)+" skipped: "+errReason(err)), nil
	}
	seen := map[string]bool{}
	for _, s := range subs {
		seen[strings.ToLower(refKey(s.Ref))] = true
	}
	byRepo := map[string][]string{}
	var repos []string
	start := len(subs)
	for _, ref := range checklistChildren(item.Body, epic) {
		key := strings.ToLower(refKey(ref))
		if seen[key] {
			continue
		}
		seen[key] = true
		repo := repoFromKey(ref.Provider)
		if _, ok := byRepo[repo]; !ok {
			repos = append(repos, repo)
		}
		byRepo[repo] = append(byRepo[repo], ref.ID)
		subs = append(subs, SubIssue{Ref: ref})
	}
	// One aliased query per repository reads the checklist children's title
	// and state; one that GitHub cannot return only leaves its own row blank.
	for _, repo := range repos {
		got, _, err := gh.issuesByNumber(ctx, repo, byRepo[repo], "title state")
		if err != nil {
			status = append(status, "issue state omitted for "+strings.ToLower(repo)+": "+errReason(err))
			continue
		}
		for i := start; i < len(subs); i++ {
			if !strings.EqualFold(repoFromKey(subs[i].Ref.Provider), repo) {
				continue
			}
			var v struct{ Title, State string }
			if raw, ok := got[subs[i].Ref.ID]; ok && json.Unmarshal(raw, &v) == nil {
				subs[i].Title, subs[i].State = v.Title, strings.ToLower(v.State)
			} else {
				status = append(status, "issue "+refKey(subs[i].Ref)+" could not be read")
			}
		}
	}
	return subs, status, nil
}

// linksNameEpic reports whether a change in the clone at path names the epic
// in its links.md. It only reads files.
func linksNameEpic(path string, epic Ref) bool {
	files, _ := filepath.Glob(filepath.Join(path, "openspec", "changes", "*", "links.md"))
	key := regexp.MustCompile(`(?i)(^|[^\w./-])` + regexp.QuoteMeta(refKey(epic)) + `(\D|$)`)
	url := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(epic.URL) + `(\D|$)`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if url.Match(b) || key.Match(b) {
			return true
		}
	}
	return false
}

// epicChildRows makes every child of the epic a row under it: the change row
// whose issue it is, else the branch row whose request closes it or whose
// branch starts with its number, else a row from the tracker alone (marked
// TrackerOnly when no clone holds its repository). A change that links the
// epic in links.md is kept under it too, epic label or not. Request listings
// the join already read (listed, by lower-case repo; nil when it failed) are
// reused; a repository whose listing fails is named once.
func epicChildRows(ctx context.Context, opts OverviewOptions, epic Ref, children []SubIssue, rows []ChangeTopology, cloned map[string]bool, listed map[string]*ChangeRequestSet) ([]ChangeTopology, []string) {
	epicKey := refKey(epic)
	for i := range rows {
		if rows[i].Epic == "" && slices.ContainsFunc(rows[i].LinkedRefs, func(k string) bool { return strings.EqualFold(k, epicKey) }) {
			rows[i].Epic = epic.URL
		}
	}

	run := opts.Topology.run
	if run == nil {
		run = runGH
	}
	listRequests := opts.Topology.changeRequests
	if listRequests == nil {
		listRequests = func(ctx context.Context, repo string) (*ChangeRequestSet, error) {
			set, err := NewGitHubProviderFuncWithRepo(repo, run).ChangeRequests(ctx)
			if err != nil {
				return nil, err
			}
			return &set, nil
		}
	}
	var status []string
	requestsOf := func(repo string) (*ChangeRequestSet, bool) {
		repo = strings.ToLower(repo)
		if set, ok := listed[repo]; ok {
			return set, set != nil
		}
		if c := opts.Topology.Cache; c != nil && !opts.Topology.RefreshRequests {
			if set, ok := c.Get(repo); ok {
				listed[repo] = &set
				return &set, true
			}
		}
		set, err := listRequests(ctx, repo)
		if err != nil {
			listed[repo] = nil
			status = append(status, "request state omitted for "+repo+": "+errReason(err))
			return nil, false
		}
		if set == nil {
			set = &ChangeRequestSet{}
		}
		if set.Repo == "" {
			set.Repo = repo
		}
		if opts.Topology.Cache != nil {
			opts.Topology.Cache.Put(repo, *set)
		}
		listed[repo] = set
		return set, true
	}

	for _, c := range children {
		repo, key := repoFromKey(c.Ref.Provider), strings.ToLower(refKey(c.Ref))
		issue := &TopologyIssue{Provider: c.Ref.Provider, ID: c.Ref.ID, URL: c.Ref.URL, State: c.State}
		idx := slices.IndexFunc(rows, func(r ChangeTopology) bool {
			return !r.NoChange && r.Issue != nil && strings.ToLower(RowKey(r)) == key
		})
		if idx < 0 {
			idx = slices.IndexFunc(rows, func(r ChangeTopology) bool {
				if !r.NoChange || r.Issue != nil || !strings.EqualFold(r.Repo, repo) {
					return false
				}
				if r.PR != nil && (ChangeRequestSet{Repo: r.Repo, Requests: []ChangeRequest{*r.PR}}).ForIssue(repo, c.Ref.ID) != nil {
					return true
				}
				m := issueInBranch.FindStringSubmatch(r.Branch)
				return m != nil && m[1] == c.Ref.ID
			})
			if idx >= 0 {
				rows[idx].Issue, rows[idx].Title = issue, c.Title
			}
		}
		if idx >= 0 {
			rows[idx].Epic = epic.URL
			if rows[idx].Issue.State == "" {
				rows[idx].Issue.State = c.State
			}
			continue
		}
		row := ChangeTopology{NoChange: true, TrackerOnly: !cloned[strings.ToLower(repo)], Repo: repo, Title: c.Title, Issue: issue, Epic: epic.URL}
		if set, ok := requestsOf(repo); ok {
			row.PR = set.ForIssue(repo, c.Ref.ID)
		} else {
			row.RequestsUnknown = true
		}
		rows = append(rows, row)
	}
	return rows, status
}
