package specsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var checkboxState = regexp.MustCompile(`(?m)^(\s*[-*]\s+)\[[ xX~>-]\]`)

// bodyFingerprint hashes the text of an issue body, ignoring what specsync or
// GitHub change without anyone editing prose: line endings, the identity
// marker, checkbox state (reconcile merges that), the design-notes section
// (it may overflow to a comment) and trailing space.
func bodyFingerprint(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if _, rest, ok := extractSection(body, "design-notes"); ok {
		body = rest
	}
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "<!-- specsync:change=") || strings.Contains(l, designNotesStubMarker) {
			continue
		}
		lines = append(lines, strings.TrimRight(checkboxState.ReplaceAllString(l, "${1}[ ]"), " \t"))
	}
	text := strings.TrimSpace(strings.Join(lines, "\n"))
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func bodyHashPath(changeDir string) string {
	return filepath.Join(changeDir, ".specsync", "body.json")
}

func loadBodyHash(changeDir, provider string) string {
	b, err := os.ReadFile(bodyHashPath(changeDir))
	if err != nil {
		return ""
	}
	m := map[string]string{}
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	return m[provider]
}

// saveBodyHash records the fingerprint of the body specsync last wrote or read
// for provider, in the gitignored change cache next to refs.json.
func saveBodyHash(changeDir, provider, body string) error {
	m := map[string]string{}
	if b, err := os.ReadFile(bodyHashPath(changeDir)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	m[provider] = bodyFingerprint(body)
	if err := os.MkdirAll(filepath.Dir(bodyHashPath(changeDir)), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(bodyHashPath(changeDir), append(b, '\n'), 0o644)
}

// editedBodyNote returns a skip note when the issue's body no longer matches
// what specsync last wrote or pulled, meaning a person edited it. It returns ""
// when there is no recorded fingerprint, the provider cannot read issues, or
// the read fails or returns nothing (a dry run reads nothing).
func editedBodyNote(ctx context.Context, prov WorkProvider, changeDir, slug string, ref *Ref) string {
	want := loadBodyHash(changeDir, prov.Name())
	reader, ok := prov.(IssueReader)
	if want == "" || !ok || ref == nil || ref.ID == "" {
		return ""
	}
	cur, err := reader.Get(ctx, ref.ID)
	if err != nil || strings.TrimSpace(cur.Body) == "" || bodyFingerprint(cur.Body) == want {
		return ""
	}
	return fmt.Sprintf("the issue text was edited on %s since the last sync, so it was not overwritten; run `specsync pull -issue %s` to read the edit into the change, or sync with -force to overwrite it", prov.Name(), ref.ID)
}

var (
	slugInBackticks = regexp.MustCompile("`([a-z0-9][a-z0-9-]*)`")
	renderedRef     = regexp.MustCompile("\\[`([a-z0-9][a-z0-9-]*)`\\]\\([^)\\s]+\\)<!-- specsync:ref -->")
	crossRepoRef    = regexp.MustCompile(`\b([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)(?:\s+|:)#(\d+)\b`)
)

// mapOutsideCode applies f to every line of text that is outside fenced code
// blocks, passing it the segments between inline code spans.
func mapOutsideCode(text string, f func(line string) string) string {
	lines := strings.Split(text, "\n")
	fenced := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fenced = !fenced
			continue
		}
		if !fenced {
			lines[i] = f(l)
		}
	}
	return strings.Join(lines, "\n")
}

// linkChangeRefs renders a backticked slug naming another change that has an
// issue as a link to it, so a reader who never runs specsync can follow it.
// refs maps slug to issue URL. Fenced code is left alone; self is not linked.
// The trailing comment lets splitBody restore the bare slug on pull.
func linkChangeRefs(body, self string, refs map[string]string) string {
	if len(refs) == 0 {
		return body
	}
	return mapOutsideCode(body, func(line string) string {
		idx := slugInBackticks.FindAllStringSubmatchIndex(line, -1)
		if len(idx) == 0 {
			return line
		}
		var b strings.Builder
		last := 0
		for _, m := range idx {
			slug := line[m[2]:m[3]]
			url, ok := refs[slug]
			if !ok || slug == self || url == "" || (m[0] > 0 && line[m[0]-1] == '[') {
				continue
			}
			b.WriteString(line[last:m[0]])
			b.WriteString("[`" + slug + "`](" + url + ")<!-- specsync:ref -->")
			last = m[1]
		}
		b.WriteString(line[last:])
		return b.String()
	})
}

// unlinkChangeRefs reverses linkChangeRefs.
func unlinkChangeRefs(body string) string {
	return renderedRef.ReplaceAllString(body, "`$1`")
}

// qualifyCrossRepoRefs writes "owner/repo #N" and "owner/repo:#N" as
// "owner/repo#N", the form GitHub links across repositories. Inline code and
// fenced blocks are left alone.
func qualifyCrossRepoRefs(body string) string {
	return mapOutsideCode(body, func(line string) string {
		parts := strings.Split(line, "`")
		for i := 0; i < len(parts); i += 2 {
			parts[i] = crossRepoRef.ReplaceAllString(parts[i], "$1#$2")
		}
		return strings.Join(parts, "`")
	})
}

// changeIssueURLs maps the slug of every other change to its issue URL for
// provider key, from the ref caches. A change with no synced issue is absent.
func changeIssueURLs(changes []Change, key string) map[string]string {
	out := map[string]string{}
	for _, c := range changes {
		refs, err := LoadRefs(c.Dir)
		if err != nil {
			continue
		}
		if r, ok := refs[key]; ok && strings.HasPrefix(r.URL, "http") {
			out[c.Slug] = r.URL
		}
	}
	return out
}

// LintReferences flags what a reader who only uses GitHub cannot follow: a
// backticked slug naming a change that has no issue yet (known maps every
// change slug to its issue URL, "" when it has none), and a cross-repository
// "owner/repo #N" that does not link. Fenced code is skipped.
func LintReferences(text string, known map[string]string) []LintFinding {
	var out []LintFinding
	inFence := false
	for i, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		for _, m := range slugInBackticks.FindAllStringSubmatch(l, -1) {
			if url, ok := known[m[1]]; ok && url == "" {
				out = append(out, LintFinding{Line: i + 1, Rule: "unlinked-change", Message: fmt.Sprintf("change %q has no issue yet, so readers on GitHub cannot follow it", m[1]), Suggestion: "sync " + m[1] + " first"})
			}
		}
		for _, m := range crossRepoRef.FindAllStringSubmatch(l, -1) {
			out = append(out, LintFinding{Line: i + 1, Rule: "cross-repo-ref", Message: fmt.Sprintf("%q does not link on GitHub", m[0]), Suggestion: m[1] + "#" + m[2]})
		}
	}
	return out
}

// ChangeIssueURLs maps every change slug under openspecDir to the issue URL in
// its ref cache, "" for a change with none, so lint can tell which slugs link.
func ChangeIssueURLs(openspecDir string) map[string]string {
	out := map[string]string{}
	changes, err := LoadChanges(openspecDir)
	if err != nil {
		return out
	}
	for _, c := range changes {
		out[c.Slug] = ""
		refs, _ := LoadRefs(c.Dir)
		for _, r := range refs {
			if strings.HasPrefix(r.URL, "http") {
				out[c.Slug] = r.URL
				break
			}
		}
	}
	return out
}
