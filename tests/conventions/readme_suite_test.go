package conventions_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/speccatalog"
	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ReadmeExampleTestSuite checks the runnable examples in the README and
// the getting started guide against their fixtures and printed results.
type ReadmeExampleTestSuite struct{}

func (s *ReadmeExampleTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 45 * time.Second}
}

// durations replaces every "(12ms)", "(<1ms)" or "(0.01s)" so two runs compare.
var durations = regexp.MustCompile(`\((<1ms|\d+(\.\d+)?(ms|s))\)`)

var (
	provenanceLine = regexp.MustCompile(`(?m)^Runs from [^\n]*\n\n`)
	packageHeading = regexp.MustCompile(`(?m)^=== \S+ — `)
)

const gettingStarted = "docs/getting-started.md"

// guideExample returns the fenced blocks of the guide's suite example, in
// order: the suite, its production code, the run command, its output, the
// spec command, its output.
func guideExample(t *gotest.T) []string {
	out := readmeBlocks(t, gettingStarted, "### Step 2: Write a Suite")
	gotest.Len(t, out, 6, "the example shows the suite, its production code, a run, its output, a spec run and its output")
	return out
}

// readmeBlocks returns the bodies of the fenced blocks of the document section
// that opens with heading and ends at the next heading of level two or three.
func readmeBlocks(t *gotest.T, file, heading string) []string {
	_, section, found := strings.Cut(readDoc(t, file), "\n"+heading+"\n")
	gotest.True(t, found, "%s has no %s section", file, heading)
	section, _, _ = strings.Cut(section, "\n## ")
	section, _, _ = strings.Cut(section, "\n### ")
	var blocks []string
	for _, part := range strings.Split(section, "\n```")[1:] {
		_, body, _ := strings.Cut(part, "\n")
		blocks = append(blocks, body)
	}
	// Fences come in pairs: an opening fence's body is a block, a closing
	// fence's "body" is the prose that follows it.
	var out []string
	for i := 0; i < len(blocks); i += 2 {
		out = append(out, strings.TrimRight(blocks[i], "\n"))
	}
	return out
}

// asShown reads a fixture from its package line with the guides' indentation.
func asShown(t *gotest.T, path string) string {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the suite's own fixture
	gotest.NoError(t, err)
	text := string(data)
	if i := strings.Index(text, "\npackage "); i >= 0 && !strings.HasPrefix(text, "package ") {
		text = text[i+1:]
	}
	return strings.TrimSpace(strings.ReplaceAll(text, "\t", "    "))
}

// dropNameLine drops a block's first line, the file-name comment.
func dropNameLine(block string) string {
	return strings.Join(strings.Split(block, "\n")[1:], "\n")
}

func (s *ReadmeExampleTestSuite) TestQuickstart(t *gotest.T) {
	report := readmeBlocks(t, "README.md", "## What should a parser keep?")
	gotest.Len(t, report, 1)
	blocks := readmeBlocks(t, "README.md", "## Run your first suite")
	gotest.Len(t, blocks, 3)
	gotest.Equal(t, "go tool gotest spec ./...", blocks[2])
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	gotest.Equal(t, asShown(t, filepath.Join(root, "site", "evidence", "settings", "settings_test.go")), blocks[1])

	// Use the checked-out runtime and CLI in place of downloading @latest.
	dir := t.TempDir()
	gotest.NoError(t, testkit.WriteModule(root, dir, "example.com/settings"))
	run := func(source string) testkit.Run {
		gotest.NoError(t, os.WriteFile(filepath.Join(dir, "settings_test.go"), []byte(source), 0o600))
		result, err := testkit.RunCLI(t.Context(), dir, "spec", "--no-color", "./...")
		gotest.NoError(t, err)
		return result
	}
	first := run(blocks[1])
	gotest.Zero(t, first.Exit, "%s", first.Stderr)
	gotest.Contains(t, durations.ReplaceAllString(first.Stdout, "(…)"), durations.ReplaceAllString(report[0], "(…)"))

	edited := run(strings.Replace(blocks[1], `"a=b"`, `"a"`, 1))
	gotest.Equal(t, 1, edited.Exit, "%s", edited.Stderr)
	gotest.Contains(t, edited.Stdout, "✓ reads the key")
	gotest.Contains(t, edited.Stdout, "✗ keeps the complete value")
}

func (s *ReadmeExampleTestSuite) TestTheFirstExampleIsTheFixture(t *gotest.T) {
	blocks := guideExample(t)
	suite := strings.Replace(dropNameLine(blocks[0]), "package user\n", "package readme\n", 1)
	code := strings.Replace(dropNameLine(blocks[1]), "package user\n", "package readme\n", 1)
	t.When("the getting started guide shows its first suite", func(w *gotest.T) {
		w.It("is the suite the fixture package holds, to the line", func(it *gotest.T) {
			gotest.Equal(it, strings.TrimSpace(suite), asShown(it, filepath.Join("testdata", "readme", "user_service_suite_test.go")))
		})
		w.It("shows the production code the fixture package holds", func(it *gotest.T) {
			gotest.Equal(it, strings.TrimSpace(code), asShown(it, filepath.Join("testdata", "readme", "user.go")))
		})
	})
}

func (s *ReadmeExampleTestSuite) TestTheFirstExampleRunsAsWritten(t *gotest.T) {
	blocks := guideExample(t)
	run, err := testkit.RunCLI(t.Context(), ".", "./testdata/readme/", "-v")
	gotest.NoError(t, err)
	t.When("the guide's first example runs with -v", func(w *gotest.T) {
		w.It("passes as written", func(it *gotest.T) {
			gotest.Equal(it, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		})
		w.It("prints every line the guide shows for it", func(it *gotest.T) {
			// Whole lines: a shortened name must not pass as a prefix of the real one.
			got := strings.Split(durations.ReplaceAllString(run.Stdout, "(…)"), "\n")
			for _, line := range strings.Split(durations.ReplaceAllString(blocks[3], "(…)"), "\n") {
				gotest.Contains(it, got, line)
			}
		})
	})
}

func (s *ReadmeExampleTestSuite) TestTheFirstExampleRendersTheSpecShown(t *gotest.T) {
	blocks := guideExample(t)
	run, err := testkit.RunCLI(t.Context(), ".", "spec", "--no-color", "./testdata/readme/")
	gotest.NoError(t, err)
	t.When("the guide's first example renders as a spec", func(w *gotest.T) {
		w.It("prints the tree the guide shows, durations aside", func(it *gotest.T) {
			gotest.Equal(it, 0, run.Exit, "stderr: %s", run.Stderr)
			want := durations.ReplaceAllString(strings.TrimSpace(blocks[5]), "(…)")
			got := durations.ReplaceAllString(strings.TrimSpace(run.Stdout), "(…)")
			// The guide names a package of its own and no checkout or run times.
			got = provenanceLine.ReplaceAllString(got, "")
			got = packageHeading.ReplaceAllString(got, "=== pkg/user — ")
			gotest.Equal(it, want, got)
		})
	})
}

func (s *ReadmeExampleTestSuite) TestTheContentsListEverySection(t *gotest.T) {
	for sub, guide := range gotest.Each(t, suiteGuides) {
		doc := readDoc(sub, guide.Name)
		want := []string{"[All guides](README.md)"}
		inFence := false
		for line := range strings.Lines(doc) {
			if strings.HasPrefix(line, "```") {
				inFence = !inFence
			}
			if heading, ok := strings.CutPrefix(strings.TrimSpace(line), "## "); ok && !inFence {
				want = append(want, "["+heading+"](#"+speccatalog.Slug(heading)+")")
			}
		}
		parts := strings.SplitN(doc, "\n\n", 3)
		gotest.Len(sub, parts, 3)
		gotest.Equal(sub, strings.Join(want, " · "), parts[1])
	}
}

func (s *ReadmeExampleTestSuite) TestTheLibraryExampleRunsUnderGoTest(t *gotest.T) {
	blocks := readmeBlocks(t, gettingStarted, "### Step 1: Use the Library in the Tests You Have")
	gotest.NotEmpty(t, blocks)
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	dir := t.TempDir()
	_, err = testkit.StagePackage(root, filepath.Join("testdata", "library"), dir, "librarymod")
	gotest.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v", "./library/")
	cmd.Dir = dir
	cmd.Env = testkit.ChildEnv(dir, "GOFLAGS=")
	out, err := cmd.CombinedOutput()
	t.When("the guide's library example runs under plain go test", func(w *gotest.T) {
		w.It("is the test the fixture package holds, to the line", func(it *gotest.T) {
			gotest.Equal(it, strings.TrimSpace(dropNameLine(blocks[0])), asShown(it, filepath.Join("testdata", "library", "price_test.go")))
		})
		w.It("passes", func(it *gotest.T) {
			gotest.NoError(it, err, "output: %s", out)
		})
		w.It("runs the nested behavior and each row as subtests", func(it *gotest.T) {
			gotest.Contains(it, string(out), "--- PASS: TestTotal/the_cart_is_empty/totals_zero")
			gotest.Contains(it, string(out), "--- PASS: TestTotal/one_item")
			gotest.Contains(it, string(out), "--- PASS: TestTotal/two_items")
		})
	})
}
