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
