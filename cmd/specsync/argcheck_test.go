package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestShadowedFlags pins the exact 2026-09-24 incident shape: a flag placed
// after a positional-looking token is never seen by fs.Parse (Go's flag
// package stops parsing at the first non-flag argument) and must be reported
// as shadowed instead of silently keeping its zero value.
func TestShadowedFlags(t *testing.T) {
	newFS := func() *flag.FlagSet {
		fs := flag.NewFlagSet("sync", flag.ContinueOnError)
		fs.String("repo", "", "")
		fs.String("change", "", "")
		fs.Bool("dry-run", false, "")
		return fs
	}

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "incident shape: url before -dry-run",
			args: []string{"-repo", "acme/app", "https://github.com/acme/app/issues/4304", "-dry-run"},
			want: []string{"-dry-run"},
		},
		{
			name: "no positional: nothing shadowed",
			args: []string{"-repo", "owner/repo", "-dry-run"},
			want: nil,
		},
		{
			name: "flags before positional: nothing shadowed",
			args: []string{"-dry-run", "-repo", "owner/repo", "some-positional"},
			want: nil,
		},
		{
			name: "value flag after positional is also shadowed",
			args: []string{"some-positional", "-repo", "owner/repo"},
			want: []string{"-repo"},
		},
		{
			name: "inline = value flag after positional",
			args: []string{"some-positional", "-repo=owner/repo"},
			want: []string{"-repo"},
		},
		{
			name: "unregistered flag after positional is not reported",
			args: []string{"some-positional", "-not-a-real-flag"},
			want: nil,
		},
		{
			name: "value flag immediately followed by another shadowed flag: both reported",
			args: []string{"some-positional", "-repo", "-dry-run"},
			want: []string{"-repo", "-dry-run"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFS()
			got := shadowedFlags(fs, tt.args)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("shadowedFlags(%v) = %v, want %v", tt.args, got, tt.want)
			}
		})
	}
}

// TestCheckArgs verifies checkArgs reports both an unconsumed-positional
// problem and a shadowed-flag problem in the same call when both are
// present — the exact combination that turned the 2026-09-24 incident's
// mistyped invocation into a full live sync with zero feedback.
func TestCheckArgs(t *testing.T) {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.String("repo", "", "")
	fs.Bool("dry-run", false, "")

	rawArgs := []string{"-repo", "acme/app", "https://github.com/acme/app/issues/4304", "-dry-run"}
	_ = fs.Parse(rawArgs)
	if fs.NArg() != 2 {
		t.Fatalf("expected 2 leftover args, got %d: %v", fs.NArg(), fs.Args())
	}

	err := checkArgsErr(fs, rawArgs, 0)
	if err == nil {
		t.Fatal("expected checkArgs to report a problem, got nil")
	}
	if !strings.Contains(err.Error(), "-dry-run") {
		t.Errorf("error %q does not name the shadowed flag -dry-run", err.Error())
	}
	if !strings.Contains(err.Error(), "https://github.com/acme/app/issues/4304") {
		t.Errorf("error %q does not name the unconsumed URL argument", err.Error())
	}
	if strings.Count(err.Error(), "-dry-run") != 1 {
		t.Errorf("error %q names -dry-run more than once — it should be reported only as shadowed, not also as a separate unexpected argument", err.Error())
	}
}

func TestMain(m *testing.M) {
	// A developer's own ~/.config/specsync must not change what the tests see.
	configDir, err := os.MkdirTemp("", "specsync-test-config")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", configDir)
	code := m.Run()
	_ = os.RemoveAll(configDir)
	if builtBinary != "" {
		_ = os.RemoveAll(filepath.Dir(builtBinary))
	}
	os.Exit(code)
}

var buildOnce sync.Once
var builtBinary string
var buildErr error

// buildSpecsyncBinary compiles the specsync CLI once per test run and
// returns the path to the resulting binary.
func buildSpecsyncBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		// Not t.TempDir(): the binary is shared across tests, and a TempDir is
		// removed when the first test that built it finishes.
		dir, err := os.MkdirTemp("", "specsync-test-bin")
		if err != nil {
			buildErr = err
			return
		}
		builtBinary = filepath.Join(dir, "specsync-test-bin")
		cmd := exec.Command("go", "build", "-o", builtBinary, ".")
		cmd.Dir = "."
		out, err := cmd.CombinedOutput()
		if err != nil {
			buildErr = err
			t.Logf("go build output: %s", out)
		}
	})
	if buildErr != nil {
		t.Fatalf("build specsync binary: %v", buildErr)
	}
	return builtBinary
}

// TestIncidentRegression reproduces the exact 2026-09-24 incident's argument
// shape end to end against the compiled binary: `specsync -repo <repo> <url>
// -dry-run` run against a directory whose openspec/changes/ holds changes
// unrelated to <repo> must fail with a clear error, make zero provider
// calls, and exit non-zero. A stub `gh` on PATH records every invocation so
// a live sync (the actual incident) would be unmistakable.
func TestIncidentRegression(t *testing.T) {
	bin := buildSpecsyncBinary(t)

	fixture := t.TempDir()
	changeDir := filepath.Join(fixture, "openspec", "changes", "unrelated-change")
	if err := os.MkdirAll(changeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(changeDir, "proposal.md"), []byte("# Unrelated change\n\n## Why\n\nUnrelated.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Stub `gh` that records every call it receives; the fix must produce
	// zero calls to it.
	binDir := t.TempDir()
	callLog := filepath.Join(binDir, "gh-calls.log")
	ghStub := "#!/bin/sh\necho \"$@\" >> " + callLog + "\necho '[]'\n"
	ghPath := filepath.Join(binDir, "gh")
	if err := os.WriteFile(ghPath, []byte(ghStub), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "-repo", "acme/app",
		"https://github.com/acme/app/issues/4304", "-dry-run")
	cmd.Dir = fixture
	cmd.Env = append(os.Environ(), "PATH="+binDir+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()

	if err == nil {
		t.Fatalf("expected non-zero exit, got success; output:\n%s", out)
	}
	if !strings.Contains(string(out), "unexpected argument") && !strings.Contains(string(out), "not applied") {
		t.Errorf("expected a clear unexpected-argument/shadowed-flag error, got:\n%s", out)
	}
	if _, statErr := os.Stat(callLog); statErr == nil {
		logged, _ := os.ReadFile(callLog)
		t.Fatalf("expected zero gh calls, got:\n%s", logged)
	}
}

// TestParseInterspersed pins epic's documented form: the title comes first
// and its value flags after it. Plain fs.Parse stops at the title and never
// applies -child, -repo or -dry-run.
func TestParseInterspersed(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantPos  []string
		wantLit  []string
		children []string
		repo     string
		dryRun   bool
	}{
		{
			name:     "title first, flags after (documented form)",
			args:     []string{"Feature X", "--repo", "owner/planning", "--child", "owner/backend#12", "--child", "frontend-slug", "--dry-run"},
			wantPos:  []string{"Feature X"},
			children: []string{"owner/backend#12", "frontend-slug"},
			repo:     "owner/planning",
			dryRun:   true,
		},
		{
			name:     "flags first, unquoted multi-word title",
			args:     []string{"-dry-run", "-child", "a", "Q3", "auth", "rework"},
			wantPos:  []string{"Q3", "auth", "rework"},
			children: []string{"a"},
			dryRun:   true,
		},
		{
			name:     "flags between title words",
			args:     []string{"Q3", "-child", "a", "rework", "-child=b"},
			wantPos:  []string{"Q3", "rework"},
			children: []string{"a", "b"},
		},
		{
			name:    "double dash keeps dash-leading words as literal text",
			args:    []string{"-dry-run", "Drop", "--", "--child", "flag"},
			wantPos: []string{"Drop"},
			wantLit: []string{"--child", "flag"},
			dryRun:  true,
		},
		{
			name:     "-- is the terminator even where a value is expected",
			args:     []string{"-repo", "--", "Title", "-child", "a"},
			wantLit:  []string{"Title", "-child", "a"},
			children: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fs := flag.NewFlagSet("epic", flag.ContinueOnError)
			var children stringSlice
			fs.Var(&children, "child", "")
			repo := fs.String("repo", "", "")
			dryRun := fs.Bool("dry-run", false, "")

			got, lit := parseInterspersed(fs, tc.args)
			if strings.Join(got, "|") != strings.Join(tc.wantPos, "|") {
				t.Errorf("positional = %q, want %q", got, tc.wantPos)
			}
			if strings.Join(lit, "|") != strings.Join(tc.wantLit, "|") {
				t.Errorf("literal = %q, want %q", lit, tc.wantLit)
			}
			if strings.Join(children, "|") != strings.Join(tc.children, "|") {
				t.Errorf("children = %q, want %q", children, tc.children)
			}
			if *repo != tc.repo || *dryRun != tc.dryRun {
				t.Errorf("repo=%q dryRun=%v, want %q %v", *repo, *dryRun, tc.repo, tc.dryRun)
			}
		})
	}
}

// TestFlagsInPositionals pins the unsplit-shell-variable case: zsh passes an
// unquoted $args as one argument, so " -child a -child b" arrives as a single
// positional and would otherwise end up in an epic's title.
func TestFlagsInPositionals(t *testing.T) {
	fs := flag.NewFlagSet("epic", flag.ContinueOnError)
	var children stringSlice
	fs.Var(&children, "child", "")
	fs.Bool("dry-run", false, "")

	got := flagsInPositionals(fs, []string{"Epic: Atlas", " -child a -child b --dry-run=true"})
	if strings.Join(got, " ") != "-child --dry-run=true" {
		t.Errorf("found %q, want [-child --dry-run=true]", got)
	}
	if got := flagsInPositionals(fs, []string{"Q3 auth rework", "-not-a-flag", "re-run"}); len(got) != 0 {
		t.Errorf("plain title words flagged: %q", got)
	}
}
