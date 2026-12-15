package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"samouly.fun/twig/internal/ui"
)

func runCLI(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	return runCLIEnv(t, stdin, nil, args...)
}

func runCLIEnv(t *testing.T, stdin string, env map[string]string, args ...string) (string, error) {
	t.Helper()
	// A config of its own, so the reader's settings never leak in.
	t.Setenv("TWIG_CONFIG", filepath.Join(t.TempDir(), "twig.json"))
	for name, value := range env {
		t.Setenv(name, value)
	}

	var out bytes.Buffer
	c := New()
	c.SetArgs(args)
	c.SetIn(strings.NewReader(stdin))
	c.SetOut(&out)
	c.SetErr(&out)
	err := c.Execute()
	return out.String(), err
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=twig", "-c", "user.email=twig@example.com"}, args...)
	c := exec.Command("git", full...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// patchRepo commits two files, changes both in the worktree, and chdirs into it.
func patchRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "keep.txt", "one\ntwo\nthree\n")
	write(t, dir, "sub/nested.txt", "nested\n")
	runGit(t, dir, "init", "-q", ".")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-qm", "base")

	write(t, dir, "keep.txt", "one\nTWO\nthree\n")
	write(t, dir, "sub/nested.txt", "nested changed\n")
	t.Chdir(dir)
	return dir
}

func TestPatchPrintsTheDiffAndNoEscapes(t *testing.T) {
	patchRepo(t)

	out, err := runCLI(t, "", "--patch")
	if err != nil {
		t.Fatalf("--patch: %v", err)
	}
	for _, want := range []string{
		"diff --git a/keep.txt b/keep.txt",
		"-two",
		"+TWO",
		"diff --git a/sub/nested.txt b/sub/nested.txt",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output is missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("a pipe was handed escapes:\n%q", out)
	}
}

func TestExitCodeReportsWhetherThereIsADiff(t *testing.T) {
	patchRepo(t)

	if _, err := runCLI(t, "", "--patch", "--exit-code"); !errors.Is(err, errDiffFound) {
		t.Fatalf("--exit-code with a change = %v, want errDiffFound", err)
	}

	runGit(t, ".", "add", ".")
	if _, err := runCLI(t, "", "--patch", "--exit-code"); err != nil {
		t.Fatalf("--exit-code with nothing to show = %v, want nil", err)
	}
}

func TestRefShowsWhatThatCommitChanged(t *testing.T) {
	dir := patchRepo(t)
	runGit(t, dir, "add", "keep.txt")
	runGit(t, dir, "commit", "-qm", "second")

	out, err := runCLI(t, "", "HEAD", "--patch")
	if err != nil {
		t.Fatalf("twig HEAD: %v", err)
	}
	if !strings.Contains(out, "+TWO") {
		t.Fatalf("HEAD did not show the commit's change:\n%s", out)
	}
	if strings.Contains(out, "nested changed") {
		t.Fatalf("HEAD showed work that is not in the commit:\n%s", out)
	}
}

func TestPathsAfterTheDashNarrowTheDiff(t *testing.T) {
	patchRepo(t)

	out, err := runCLI(t, "", "--patch", "--", "sub/")
	if err != nil {
		t.Fatalf("twig --patch -- sub/: %v", err)
	}
	if !strings.Contains(out, "sub/nested.txt") {
		t.Fatalf("the pathspec dropped the file it named:\n%s", out)
	}
	if strings.Contains(out, "keep.txt") {
		t.Fatalf("the pathspec kept a file outside it:\n%s", out)
	}
}

func TestStagedShowsTheIndexAndNothingElse(t *testing.T) {
	dir := patchRepo(t)
	runGit(t, dir, "add", "keep.txt")

	out, err := runCLI(t, "", "--staged", "--patch")
	if err != nil {
		t.Fatalf("--staged: %v", err)
	}
	if !strings.Contains(out, "keep.txt") {
		t.Fatalf("the staged change is missing:\n%s", out)
	}
	if strings.Contains(out, "nested.txt") {
		t.Fatalf("--staged showed work that is not in the index:\n%s", out)
	}
}

func TestColorAlwaysPaintsTheTextOutput(t *testing.T) {
	patchRepo(t)

	out, err := runCLI(t, "", "--patch", "--color", "always")
	if err != nil {
		t.Fatalf("--color always: %v", err)
	}
	if !strings.Contains(out, "\x1b[") {
		t.Fatalf("--color always printed no colour:\n%q", out)
	}
}

func TestRefusalsReadLikeAPhrase(t *testing.T) {
	patchRepo(t)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"one", "two", "three"}, "at most two refs"},
		{[]string{"--staged", "HEAD"}, "a staged view takes no ref"},
		{[]string{"nosuchref"}, "no such ref"},
		{[]string{"--color", "purple", "--patch"}, "unknown color mode"},
		{[]string{"--", ""}, "empty path after --"},
	} {
		_, err := runCLI(t, "", tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v = %v, want it to say %q", tc.args, err, tc.want)
		}
	}
}

func TestOutsideARepositoryTheErrorNamesTheWayOut(t *testing.T) {
	t.Chdir(t.TempDir())

	_, err := runCLI(t, "", "--patch")
	if err == nil || !strings.Contains(err.Error(), "-C") {
		t.Fatalf("outside a repository = %v, want it to name -C", err)
	}
}

// TWIG_CONFIG has to name the file that is read, not only the one written.
func TestTwigConfigIsTheFileThatIsRead(t *testing.T) {
	dir := patchRepo(t)
	write(t, dir, "long.txt", "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\n")
	runGit(t, dir, "add", "long.txt")
	runGit(t, dir, "commit", "-qm", "long")
	write(t, dir, "long.txt", "l1\nl2\nl3\nl4\nL5\nl6\nl7\nl8\nl9\nl10\n")

	cfgDir := t.TempDir()
	write(t, cfgDir, "twig.json", `{"context": 1}`)
	cfgPath := filepath.Join(cfgDir, "twig.json")

	out, err := runCLIEnv(t, "", map[string]string{"TWIG_CONFIG": cfgPath}, "--patch", "--", "long.txt")
	if err != nil {
		t.Fatalf("--patch with TWIG_CONFIG: %v", err)
	}
	if !strings.Contains(out, "@@ -4,3 +4,3 @@") {
		t.Fatalf("the configured context did not reach the diff:\n%s", out)
	}
}

func TestAConfigPathThatIsNotThereIsReported(t *testing.T) {
	patchRepo(t)

	missing := filepath.Join(t.TempDir(), "gone.json")
	_, err := runCLI(t, "", "--config", missing, "--patch")
	if err == nil || !strings.Contains(err.Error(), "read config") {
		t.Fatalf("--config missing = %v, want it to complain", err)
	}
}

func TestPatchColorAlwaysRespectsSyntaxFalseConfig(t *testing.T) {
	dir := patchRepo(t)
	write(t, dir, "code.go", "package main\n\nfunc old() int { return 1 }\n")
	runGit(t, dir, "add", "code.go")
	runGit(t, dir, "commit", "-qm", "add go file")
	write(t, dir, "code.go", "package main\n\nfunc next() int { return 2 }\n")

	withSyntax, err := runCLI(t, "", "--patch", "--color=always", "--", "code.go")
	if err != nil {
		t.Fatalf("--patch --color=always: %v", err)
	}
	if !strings.Contains(withSyntax, "\x1b[38;2;") {
		t.Fatalf("expected syntax RGB escapes with default config:\n%q", withSyntax)
	}

	cfgDir := t.TempDir()
	write(t, cfgDir, "twig.json", `{"syntax": false}`)
	cfgPath := filepath.Join(cfgDir, "twig.json")

	out, err := runCLI(t, "", "--config", cfgPath, "--patch", "--color=always", "--", "code.go")
	if err != nil {
		t.Fatalf("--patch --color=always with syntax=false: %v", err)
	}
	for _, want := range []string{"\x1b[31m-func old()", "\x1b[32m+func next()", "\x1b[36m@@"} {
		if !strings.Contains(out, want) {
			t.Fatalf("diff ANSI colour missing %q:\n%q", want, out)
		}
	}
	if strings.Contains(out, "\x1b[38;2;") || strings.Contains(out, "\x1b[1;38;2;") {
		t.Fatalf("syntax=false still emitted syntax token RGB escapes:\n%q", out)
	}
}

func TestAllFlagReachesInteractiveStartup(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want bool
	}{
		{name: "default"},
		{name: "long", args: []string{"--all"}, want: true},
		{name: "short", args: []string{"-a"}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patchRepo(t)

			previousTerminal, previousRun := rootStdoutIsTerminal, runRootUI
			rootStdoutIsTerminal = func() bool { return true }
			var got ui.Options
			called := false
			runRootUI = func(_ context.Context, opts ui.Options) error {
				called = true
				got = opts
				return nil
			}
			t.Cleanup(func() {
				rootStdoutIsTerminal, runRootUI = previousTerminal, previousRun
			})

			if _, err := runCLI(t, "", tc.args...); err != nil {
				t.Fatalf("twig %v: %v", tc.args, err)
			}
			if !called {
				t.Fatal("the interactive viewer was not started")
			}
			if got.ShowAllChanges != tc.want {
				t.Fatalf("ShowAllChanges = %v, want %v", got.ShowAllChanges, tc.want)
			}
		})
	}
}

func TestAllFlagHelp(t *testing.T) {
	root := New()
	flag := root.Flags().Lookup("all")
	if flag == nil {
		t.Fatal("--all is not registered")
	}
	if flag.Shorthand != "a" {
		t.Fatalf("--all shorthand = %q, want a", flag.Shorthand)
	}
	if got := root.Flags().ShorthandLookup("a"); got != flag {
		t.Fatalf("-a resolves to %v, want --all", got)
	}
	if flag.DefValue != "false" {
		t.Fatalf("--all default = %q, want false", flag.DefValue)
	}

	help, err := runCLI(t, "", "--help")
	if err != nil {
		t.Fatalf("twig --help: %v", err)
	}
	for _, want := range []string{"-a, --all", "start with all changes in one document", "twig --all"} {
		if !strings.Contains(help, want) {
			t.Errorf("help is missing %q:\n%s", want, help)
		}
	}
}

func TestAllFlagLeavesTextOutputUnchanged(t *testing.T) {
	patchRepo(t)
	previousTerminal, previousRun := rootStdoutIsTerminal, runRootUI
	rootStdoutIsTerminal = func() bool { return false }
	runRootUI = func(context.Context, ui.Options) error {
		t.Fatal("non-terminal output opened the interactive viewer")
		return nil
	}
	t.Cleanup(func() {
		rootStdoutIsTerminal, runRootUI = previousTerminal, previousRun
	})

	for _, tc := range []struct {
		name     string
		args     []string
		baseline []string
	}{
		{name: "long with patch", args: []string{"--all", "--patch"}, baseline: []string{"--patch"}},
		{name: "short with patch", args: []string{"-a", "--patch"}, baseline: []string{"--patch"}},
		{name: "long redirected", args: []string{"--all"}},
		{name: "short redirected", args: []string{"-a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := runCLI(t, "", tc.baseline...)
			if err != nil {
				t.Fatalf("baseline twig %v: %v", tc.baseline, err)
			}
			got, err := runCLI(t, "", tc.args...)
			if err != nil {
				t.Fatalf("twig %v: %v", tc.args, err)
			}
			if got != want {
				t.Fatalf("twig %v changed text output:\n%q\nwant:\n%q", tc.args, got, want)
			}
			if !strings.Contains(got, "diff --git") {
				t.Fatalf("text output is not a diff:\n%q", got)
			}
		})
	}
}
