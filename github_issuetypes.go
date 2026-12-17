package specsync

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// ClassifyKind returns the issue type a new issue of kind gets in this repo,
// and the kind label it gets instead. The type is the exactly mapped name, set
// only when the repo offers it enabled; no other type is substituted. The kind
// label is added only under the -labels opt-in, and only without a type.
func (p *GitHubProvider) ClassifyKind(ctx context.Context, kind string, labels bool) (string, string) {
	if want := p.Kinds.TypeFor(kind); want != "" {
		for _, t := range p.issueTypes(ctx) {
			if strings.EqualFold(t, want) {
				return t, ""
			}
		}
	}
	if labels {
		return "", p.Kinds.LabelFor(kind)
	}
	return "", ""
}

// issueTypes returns the repo's enabled issue types, looked up once per run.
// A failed or empty lookup (no types set up, GitHub Enterprise without types,
// an older API) means none, with one notice.
func (p *GitHubProvider) issueTypes(ctx context.Context) []string {
	p.typesOnce.Do(func() {
		repo, _ := p.resolveRepo(ctx)
		owner, name, ok := strings.Cut(repo, "/")
		if !ok {
			return
		}
		query := `
		query($owner: String!, $repo: String!) {
			repository(owner: $owner, name: $repo) {
				issueTypes(first: 50) {
					nodes {
						name
						isEnabled
					}
				}
			}
		}
	`
		var out struct {
			Repository struct {
				IssueTypes struct {
					Nodes []struct {
						Name      string `json:"name"`
						IsEnabled bool   `json:"isEnabled"`
					} `json:"nodes"`
				} `json:"issueTypes"`
			} `json:"repository"`
		}
		if err := p.graphql(ctx, "readIssueTypes", query, &out, "-f", "owner="+owner, "-f", "repo="+name); err != nil {
			p.notice("%s: issue types unavailable (%v); no types set this run", repo, err)
			return
		}
		for _, n := range out.Repository.IssueTypes.Nodes {
			if n.IsEnabled {
				p.types = append(p.types, n.Name)
			}
		}
		if len(p.types) == 0 {
			p.notice("%s offers no issue types; no types set this run", repo)
		}
	})
	return p.types
}

// setIssueType sets a new issue's type through the REST API and returns the
// type it set and the label it added instead. Classification never fails a
// sync: a refusal (permission, a disabled type) is one notice, and the issue
// gets fallbackLabel instead when it is not "" (the -labels opt-in).
func (p *GitHubProvider) setIssueType(ctx context.Context, num, name, fallbackLabel string) (setType, addedLabel string) {
	repo, _ := p.resolveRepo(ctx)
	var err error
	if repo == "" {
		err = fmt.Errorf("no repository resolved")
	} else {
		_, err = p.run(ctx, "api", "-X", "PATCH", fmt.Sprintf("repos/%s/issues/%s", repo, num), "-f", "type="+name)
	}
	if err == nil {
		return name, ""
	}
	if fallbackLabel == "" {
		p.notice("could not set issue type %s on %s#%s (%v); left without a type", name, repo, num, err)
		return "", ""
	}
	p.notice("could not set issue type %s on %s#%s (%v); labelled %s instead", name, repo, num, err, fallbackLabel)
	err = p.EnsureLabels(ctx, []string{fallbackLabel})
	if err == nil {
		err = p.ApplyLabelDelta(ctx, num, []string{fallbackLabel}, nil)
	}
	if err != nil {
		p.notice("could not label %s#%s %s (%v)", repo, num, fallbackLabel, err)
		return "", ""
	}
	return "", fallbackLabel
}

func (p *GitHubProvider) notice(format string, a ...any) {
	w := p.notices
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprintf(w, "specsync: notice: "+format+"\n", a...)
}
