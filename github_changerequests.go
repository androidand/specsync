package specsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// defaultChangeRequestLimit bounds one gh listing. A full page is reported as
// possibly truncated.
//
// The page is 100 and the query leaves out `commits`: with it GitHub's GraphQL
// node limit rejects more than about 40 requests per page. The commit count
// comes from local git instead.
const defaultChangeRequestLimit = 100

type ghCheck struct {
	Typename   string `json:"__typename"`
	Name       string `json:"name"`
	Context    string `json:"context"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

type ghChangeRequest struct {
	Number      int    `json:"number"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	State       string `json:"state"`
	IsDraft     bool   `json:"isDraft"`
	HeadRefName string `json:"headRefName"`
	HeadRefOid  string `json:"headRefOid"`
	Author      struct {
		Login string `json:"login"`
	} `json:"author"`
	CrossRepo      bool   `json:"isCrossRepository"`
	BaseRefName    string `json:"baseRefName"`
	ReviewDecision string `json:"reviewDecision"`
	Mergeable      string `json:"mergeable"`
	Additions      int    `json:"additions"`
	Deletions      int    `json:"deletions"`
	ChangedFiles   int    `json:"changedFiles"`
	Closing        []struct {
		Number     int `json:"number"`
		Repository struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
		} `json:"repository"`
	} `json:"closingIssuesReferences"`
	Checks []ghCheck `json:"statusCheckRollup"`
}

// ChangeRequests lists the repo's pull requests, all states, with one gh call.
// When that page is full, older open requests may be missing, so the open ones
// are listed again and merged in. When GitHub times out on the check rollups of
// a busy repo, all states are listed without them and the open ones, the only
// ones whose checks matter, are listed again with them.
func (p *GitHubProvider) ChangeRequests(ctx context.Context) (ChangeRequestSet, error) {
	limit := p.changeRequestLimit
	if limit == 0 {
		limit = defaultChangeRequestLimit
	}
	all, err := p.listChangeRequests(ctx, "all", limit, true)
	light := false
	if err != nil && isGatewayFailure(err) {
		all, err = p.listChangeRequests(ctx, "all", limit, false)
		light = true
	}
	if err != nil {
		return ChangeRequestSet{}, err
	}
	set := ChangeRequestSet{Truncated: len(all) >= limit}
	at := map[int]int{}
	for _, r := range all {
		at[r.Number] = len(set.Requests)
		cr := r.toChangeRequest()
		// Listed without check rollups: an open request's checks stay unknown unless the open listing below fills them.
		cr.Checks.Unknown = light && cr.State == "open"
		set.Requests = append(set.Requests, cr)
	}
	if set.Truncated || light {
		if open, err := p.listChangeRequests(ctx, "open", limit, true); err == nil {
			for _, r := range open {
				if i, ok := at[r.Number]; ok {
					set.Requests[i] = r.toChangeRequest()
					continue
				}
				set.Requests = append(set.Requests, r.toChangeRequest())
			}
			if set.Truncated {
				set.Truncated = len(open) >= limit
			}
		}
	}
	return set.withThreads(ctx, p), nil
}

// isGatewayFailure reports a GitHub 502/503/504, or the GraphQL error GitHub
// answers with HTTP 200 when a query times out, which a heavy query on a busy
// repo produces instead of an answer.
func isGatewayFailure(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "HTTP 502") || strings.Contains(msg, "HTTP 503") || strings.Contains(msg, "HTTP 504") ||
		strings.Contains(msg, "may be the result of a timeout")
}

// listChangeRequests runs one `gh pr list` for the given state.
func (p *GitHubProvider) listChangeRequests(ctx context.Context, state string, limit int, checks bool) ([]ghChangeRequest, error) {
	fields := "number,url,title,state,isDraft,headRefName,headRefOid,author,isCrossRepository,baseRefName,reviewDecision,mergeable," +
		"additions,deletions,changedFiles,closingIssuesReferences"
	if checks {
		fields += ",statusCheckRollup"
	}
	args := append([]string{"pr", "list"}, p.repoFlag()...)
	args = append(args, "--state", state, "--limit", strconv.Itoa(limit), "--json", fields)
	out, err := p.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var raw []ghChangeRequest
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil, fmt.Errorf("parse gh pr list: %w", err)
	}
	return raw, nil
}

// withThreads fills in unresolved review thread counts for open requests.
// They are a nice-to-have: GraphQL only, and a failure leaves them unknown
// instead of failing the listing.
func (set ChangeRequestSet) withThreads(ctx context.Context, p *GitHubProvider) ChangeRequestSet {
	anyOpen := false
	for _, r := range set.Requests {
		anyOpen = anyOpen || r.State == "open"
	}
	if !anyOpen {
		return set
	}
	if counts, err := p.unresolvedThreads(ctx); err == nil {
		for i := range set.Requests {
			if n, ok := counts[set.Requests[i].Number]; ok && set.Requests[i].State == "open" {
				n := n
				set.Requests[i].UnresolvedThreads = &n
			}
		}
	}
	return set
}

const unresolvedThreadsQuery = `query($owner:String!,$name:String!){repository(owner:$owner,name:$name){` +
	`pullRequests(states:OPEN,first:50,orderBy:{field:UPDATED_AT,direction:DESC}){nodes{number ` +
	`reviewThreads(first:100){nodes{isResolved}}}}}}`

// unresolvedThreads returns the unresolved review thread count per open
// request number, from one GraphQL call (the CLI's listing has no thread data).
func (p *GitHubProvider) unresolvedThreads(ctx context.Context) (map[int]int, error) {
	repo, _ := p.resolveRepo(ctx)
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return nil, fmt.Errorf("repo %q is not owner/name", repo)
	}
	out, err := p.run(ctx, "api", "graphql", "-f", "query="+unresolvedThreadsQuery, "-f", "owner="+owner, "-f", "name="+name)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data struct {
			Repository struct {
				PullRequests struct {
					Nodes []struct {
						Number        int `json:"number"`
						ReviewThreads struct {
							Nodes []struct {
								IsResolved bool `json:"isResolved"`
							} `json:"nodes"`
						} `json:"reviewThreads"`
					} `json:"nodes"`
				} `json:"pullRequests"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		return nil, fmt.Errorf("parse graphql: %w", err)
	}
	counts := map[int]int{}
	for _, pr := range resp.Data.Repository.PullRequests.Nodes {
		n := 0
		for _, th := range pr.ReviewThreads.Nodes {
			if !th.IsResolved {
				n++
			}
		}
		counts[pr.Number] = n
	}
	return counts, nil
}

func (r ghChangeRequest) toChangeRequest() ChangeRequest {
	cr := ChangeRequest{
		Number:         r.Number,
		URL:            r.URL,
		Title:          r.Title,
		State:          strings.ToLower(r.State),
		Draft:          r.IsDraft,
		Branch:         r.HeadRefName,
		HeadSHA:        r.HeadRefOid,
		Author:         r.Author.Login,
		Fork:           r.CrossRepo,
		Base:           r.BaseRefName,
		ReviewDecision: strings.ToLower(r.ReviewDecision),
		Mergeable:      strings.ToLower(r.Mergeable),
		Size:           ChangeRequestSize{Files: r.ChangedFiles, Additions: r.Additions, Deletions: r.Deletions},
	}
	for _, c := range r.Closing {
		cr.Closes = append(cr.Closes, strconv.Itoa(c.Number))
		if c.Repository.Name != "" && c.Repository.Owner.Login != "" {
			cr.ClosesRefs = append(cr.ClosesRefs, c.Repository.Owner.Login+"/"+c.Repository.Name+"#"+strconv.Itoa(c.Number))
		}
	}
	var failing []string
	for _, c := range r.Checks {
		name, outcome := c.outcome()
		switch outcome {
		case "pass":
			cr.Checks.Pass++
		case "fail":
			cr.Checks.Fail++
			failing = append(failing, name)
		default:
			cr.Checks.Pending++
		}
	}
	cr.Checks.Failing = sortedUnique(failing)
	return cr
}

// outcome maps a CheckRun or StatusContext to its name and pass, fail or pending.
func (c ghCheck) outcome() (name, outcome string) {
	if c.Typename == "StatusContext" {
		switch c.State {
		case "SUCCESS":
			return c.Context, "pass"
		case "FAILURE", "ERROR":
			return c.Context, "fail"
		}
		return c.Context, "pending"
	}
	if c.Status != "COMPLETED" {
		return c.Name, "pending"
	}
	switch c.Conclusion {
	case "SUCCESS", "NEUTRAL", "SKIPPED":
		return c.Name, "pass"
	case "STALE", "ACTION_REQUIRED":
		return c.Name, "pending"
	}
	return c.Name, "fail"
}

// reviewersBatch is how many requests one reviewers query names.
const reviewersBatch = 40

// reviewerFields is what is asked of each request. A requested reviewer is a
// User, a Mannequin, a Bot (a code reviewer such as Copilot) or a Team.
const reviewerFields = `number ` +
	`reviewRequests(first:30){totalCount nodes{requestedReviewer{__typename ... on User{login} ... on Mannequin{login} ... on Bot{login} ... on Team{name slug}}}} ` +
	`latestOpinionatedReviews(first:50){totalCount nodes{author{login} state}}`

// reviewersQuery names each request by number, as pr<number>.
func reviewersQuery(numbers []int) string {
	var b strings.Builder
	b.WriteString("query($owner:String!,$name:String!){repository(owner:$owner,name:$name){")
	for _, n := range numbers {
		fmt.Fprintf(&b, "pr%d:pullRequest(number:%d){%s} ", n, n, reviewerFields)
	}
	b.WriteString("}}")
	return b.String()
}

// Reviewers returns, for the given requests, who is asked to review each and
// each reviewer's standing verdict, with one GraphQL call per batch of requests.
// It uses latestOpinionatedReviews, a reviewer's latest approval, change request
// or dismissal, so a later comment does not hide an approval and the list does
// not run into the 100-review cap of `gh pr list --json reviews`, which returns
// the oldest 100 reviews of a request. Asking for exactly the requests shown is
// cheaper than listing the repository's open ones, and exact.
func (p *GitHubProvider) Reviewers(ctx context.Context, numbers []int) (map[int]RequestReviewers, error) {
	repo := p.resolved.Repo
	if repo == "" {
		resolved, err := NewRepoResolverFunc(p.explicit, p.run).Resolve(ctx)
		if err != nil {
			return nil, fmt.Errorf("resolve the repository: %w", err)
		}
		repo = resolved.Repo
	}
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return nil, fmt.Errorf("repository %q is not owner/name", repo)
	}
	res := map[int]RequestReviewers{}
	for start := 0; start < len(numbers); start += reviewersBatch {
		batch := numbers[start:min(start+reviewersBatch, len(numbers))]
		out, runErr := p.run(ctx, "api", "graphql", "-f", "query="+reviewersQuery(batch), "-f", "owner="+owner, "-f", "name="+name)
		if runErr != nil {
			// gh exits non-zero when any field errs, for example a team's name
			// without read:org or a number that is no request. The data beside
			// the errors still answers for the other requests.
			var ge *GHError
			if !errors.As(runErr, &ge) || strings.TrimSpace(ge.Stdout) == "" {
				return nil, runErr
			}
			out = ge.Stdout
		}
		got, err := parseReviewers(out)
		if err != nil {
			if runErr != nil {
				return nil, runErr
			}
			return nil, err
		}
		for n, rr := range got {
			res[n] = rr
		}
	}
	return res, nil
}

type ghReviewerNode struct {
	Number         int `json:"number"`
	ReviewRequests struct {
		TotalCount int `json:"totalCount"`
		Nodes      []struct {
			Reviewer struct {
				Login string `json:"login"`
				Name  string `json:"name"`
				Slug  string `json:"slug"`
			} `json:"requestedReviewer"`
		} `json:"nodes"`
	} `json:"reviewRequests"`
	Latest struct {
		TotalCount int `json:"totalCount"`
		Nodes      []struct {
			Author struct {
				Login string `json:"login"`
			} `json:"author"`
			State string `json:"state"`
		} `json:"nodes"`
	} `json:"latestOpinionatedReviews"`
}

// parseReviewers reads a reviewersQuery response: a repository whose fields are
// the aliased requests. A request that was not found is null and left out. An
// error is scoped by its path: one under a request's alias leaves only that
// request out, as unknown, since a field that erred (a team's name, say) is
// null and the request's lists would be wrong. An error outside every request,
// with no repository returned, fails the whole response.
func parseReviewers(out string) (map[int]RequestReviewers, error) {
	var resp struct {
		Data struct {
			Repository map[string]*ghReviewerNode `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
			Path    []any  `json:"path"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		return nil, fmt.Errorf("parse graphql: %w", err)
	}
	erred := map[string]bool{}
	var global []string
	for _, e := range resp.Errors {
		if len(e.Path) >= 2 && e.Path[0] == "repository" {
			if alias, ok := e.Path[1].(string); ok {
				erred[alias] = true
				continue
			}
		}
		global = append(global, e.Message)
	}
	if resp.Data.Repository == nil && len(resp.Errors) > 0 {
		if len(global) == 0 {
			global = append(global, resp.Errors[0].Message)
		}
		return nil, fmt.Errorf("graphql: %s", strings.Join(global, "; "))
	}
	res := map[int]RequestReviewers{}
	for alias, pr := range resp.Data.Repository {
		if pr == nil || erred[alias] {
			continue
		}
		var rr RequestReviewers
		for _, q := range pr.ReviewRequests.Nodes {
			switch {
			case q.Reviewer.Login != "":
				rr.Requested = append(rr.Requested, q.Reviewer.Login)
			case q.Reviewer.Slug != "":
				rr.Requested = append(rr.Requested, "team:"+q.Reviewer.Slug)
			case q.Reviewer.Name != "":
				rr.Requested = append(rr.Requested, "team:"+q.Reviewer.Name)
			}
		}
		rr.Requested = sortedUnique(rr.Requested)
		for _, v := range pr.Latest.Nodes {
			if v.Author.Login != "" {
				rr.Reviews = append(rr.Reviews, ChangeRequestReview{Reviewer: v.Author.Login, State: strings.ToLower(v.State)})
			}
		}
		sort.Slice(rr.Reviews, func(i, j int) bool { return rr.Reviews[i].Reviewer < rr.Reviews[j].Reviewer })
		rr.Incomplete = pr.ReviewRequests.TotalCount > len(pr.ReviewRequests.Nodes) || pr.Latest.TotalCount > len(pr.Latest.Nodes)
		res[pr.Number] = rr
	}
	return res, nil
}
