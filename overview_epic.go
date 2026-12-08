package specsync

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// epicChecklistEntry matches a checklist line naming an issue as owner/repo#N.
var epicChecklistEntry = regexp.MustCompile(`(?m)^\s*[-*]\s+\[[ xX]\]\s+([\w.-]+/[\w.-]+)#(\d+)\b`)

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

// epicChildren reads the children an epic names on the tracker: its native
// sub-issues, then the owner/repo#N entries of its body's checklist for
// children that cannot be sub-issues, deduped by repository and number. A
// checklist child's state that cannot be read is left empty and its
// repository named in the returned status, once.
func epicChildren(ctx context.Context, run func(context.Context, ...string) (string, error), epic Ref) ([]SubIssue, []string, error) {
	gh := NewGitHubProviderFuncWithRepo(repoFromKey(epic.Provider), run)
	subs, err := gh.SubIssues(ctx, epic)
	if err != nil {
		return nil, nil, err
	}
	item, err := gh.Get(ctx, epic.ID)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	for _, s := range subs {
		seen[strings.ToLower(refKey(s.Ref))] = true
	}
	var status []string
	failed := map[string]bool{}
	for _, m := range epicChecklistEntry.FindAllStringSubmatch(item.Body, -1) {
		repo, id := m[1], m[2]
		key := strings.ToLower(repo + "#" + id)
		if seen[key] {
			continue
		}
		seen[key] = true
		child := SubIssue{Ref: Ref{Provider: "github:" + repo, ID: id, URL: "https://github.com/" + repo + "/issues/" + id}}
		if !failed[repo] {
			out, err := run(ctx, "issue", "view", id, "-R", repo, "--json", "title,state")
			var v struct{ Title, State string }
			if err == nil {
				err = json.Unmarshal([]byte(out), &v)
			}
			if err != nil {
				failed[repo] = true
				status = append(status, "issue state omitted for "+repo+": "+errReason(err))
			} else {
				child.Title, child.State = v.Title, strings.ToLower(v.State)
			}
		}
		subs = append(subs, child)
	}
	return subs, status, nil
}

// epicChildRows makes every child of the epic a row under it: the change row
// whose issue it is, else the branch row whose request closes it or whose
// branch starts with its number, else a row from the tracker alone (marked
// TrackerOnly when no clone holds its repository). A change that links the
// epic in links.md is kept under it too, epic label or not. The status names
// each repository whose requests could not be read, once.
func epicChildRows(ctx context.Context, opts OverviewOptions, epic Ref, children []SubIssue, rows []ChangeTopology, cloned map[string]bool) ([]ChangeTopology, []string) {
	epicKey := refKey(epic)
	for i := range rows {
		if rows[i].Epic == "" && slices.Contains(rows[i].LinkedRefs, epicKey) {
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
	sets, failed := map[string]*ChangeRequestSet{}, map[string]bool{}
	requestsOf := func(repo string) *ChangeRequestSet {
		if set, ok := sets[repo]; ok || failed[repo] {
			return set
		}
		if c := opts.Topology.Cache; c != nil && !opts.Topology.RefreshRequests {
			if set, ok := c.Get(repo); ok {
				sets[repo] = &set
				return &set
			}
		}
		set, err := listRequests(ctx, repo)
		if err != nil {
			failed[repo] = true
			status = append(status, "request state omitted for "+repo+": "+errReason(err))
			return nil
		}
		if set != nil && set.Repo == "" {
			set.Repo = repo
		}
		if set != nil && opts.Topology.Cache != nil {
			opts.Topology.Cache.Put(repo, *set)
		}
		sets[repo] = set
		return set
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
		if set := requestsOf(repo); set != nil {
			row.PR = set.ForIssue(repo, c.Ref.ID)
		} else if failed[repo] {
			row.RequestsUnknown = true
		}
		rows = append(rows, row)
	}
	return rows, status
}
