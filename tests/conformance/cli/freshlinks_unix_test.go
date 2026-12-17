//go:build unix

package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CLIInputHashLinksTestSuite: what a hash reads of a testdata tree that
// holds links, a pipe or links back into itself.
type CLIInputHashLinksTestSuite struct{}

// SuiteConfig: up to three runs of a staged module; a run that never ends
// is stopped at hashBound and killed 5s later.
func (s *CLIInputHashLinksTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 2 * time.Minute}
}

const hashBound = 45 * time.Second

// runWithin is run, stopped at hashBound.
func (tr freshTree) runWithin(t *gotest.T, args ...string) testkit.Run {
	ctx, cancel := context.WithTimeout(testkit.WithStopGrace(t.Context(), 5*time.Second), hashBound)
	run, err := testkit.RunCLIWithEnv(ctx, tr.dir, inCache(tr.cache), args...)
	cancel()
	gotest.NoError(t, err)
	return run
}

func (s *CLIInputHashLinksTestSuite) TestADirectoryLinkedIntoTestdata(t *gotest.T) {
	tr := stageFresh(t)
	gotest.NoError(t, os.Symlink(filepath.Join("..", "..", "notes"), filepath.Join(tr.dir, "c", "testdata", "notes")))
	gotest.NoError(t, os.Symlink(filepath.Join("..", "notes"), filepath.Join(tr.dir, "a", "testdata")))
	// No test reads the file: only the hash can see it change.
	gotest.NoError(t, os.WriteFile(filepath.Join(tr.dir, "notes", "unread.txt"), []byte("one\n"), 0o600))
	file, run := tr.stream(t, "./a/", "./b/", "./c/")
	gotest.Equal(t, 0, run.Exit, "stderr: %s", run.Stderr)
	tr.edit(t, "notes/unread.txt", "edited\n")
	doc := tr.check(t, file)
	changed := tr.run(t, "--changed", "./a/", "./b/", "./c/")

	t.When("a file changes after a run that a package's testdata reaches through a link to a directory, or through a testdata that is such a link", func(w *gotest.T) {
		w.It("--changed runs each such package again, and no other", func(it *gotest.T) {
			gotest.Equal(it, 0, changed.Exit, "stderr: %s", changed.Stderr)
			gotest.Equal(it, []string{"fresh/a", "fresh/c"}, ranPackages(changed.Stdout), "stdout: %s", changed.Stdout)
			gotest.Contains(it, changed.Stderr, "changed only: 2 ran, 1 unchanged")
		})
		w.It("spec --check-fresh of the earlier run's stream marks them stale and the others current", func(it *gotest.T) {
			gotest.Equal(it, map[string]string{"fresh/a": "stale", "fresh/b": "current", "fresh/c": "stale"}, doc.freshness())
			gotest.Equal(it, 2, doc.Stats.Stale)
		})
	})
}

func (s *CLIInputHashLinksTestSuite) TestANamedPipeUnderTestdata(t *gotest.T) {
	tr := stageFresh(t)
	gotest.NoError(t, syscall.Mkfifo(filepath.Join(tr.dir, "c", "testdata", "pipe"), 0o600))
	first := tr.runWithin(t, "-json", "./a/", "./b/", "./c/")
	var unchanged, edited testkit.Run
	if first.Exit == 0 {
		unchanged = tr.runWithin(t, "--changed", "./a/", "./b/", "./c/")
		tr.edit(t, "c/testdata/fixture.txt", "edited\n")
		edited = tr.runWithin(t, "--changed", "./a/", "./b/", "./c/")
	}

	t.When("a run is made of packages one of whose testdata holds a named pipe", func(w *gotest.T) {
		w.It("exits 0 with its stream closed, each package's verdict stamped with an InputHash", func(it *gotest.T) {
			gotest.Equal(it, 0, first.Exit, "stderr: %s", first.Stderr)
			hashes, _ := verdictHashes(it, first.Stdout)
			gotest.Len(it, hashes, 3)
			for pkg, h := range hashes {
				gotest.Regexp(it, "^[0-9a-f]{32}$", h, pkg)
			}
			_, last := streamEnds(it, first.Stdout)
			gotest.Equal(it, "gotest run", last.Package)
			gotest.NotZero(it, last.Result)
		})
		w.It("--changed after it runs nothing, and only that package once a file beside the pipe changed", func(it *gotest.T) {
			gotest.Equal(it, 0, first.Exit)
			gotest.Empty(it, ranPackages(unchanged.Stdout))
			gotest.Contains(it, unchanged.Stderr, "changed only: 0 ran, 3 unchanged")
			gotest.Equal(it, []string{"fresh/c"}, ranPackages(edited.Stdout))
			gotest.Contains(it, edited.Stderr, "changed only: 1 ran, 2 unchanged")
		})
	})
}

func (s *CLIInputHashLinksTestSuite) TestLinksBackIntoTheirOwnTree(t *gotest.T) {
	tr := stageFresh(t)
	gotest.NoError(t, os.Symlink(".", filepath.Join(tr.dir, "c", "testdata", "again")))
	gotest.NoError(t, os.Symlink(".", filepath.Join(tr.dir, "c", "testdata", "self")))
	run := tr.runWithin(t, "-json", "./c/")

	t.When("a run is made of a package whose testdata holds two links to the directory that holds them", func(w *gotest.T) {
		w.It("exits 0 with its stream closed, the package's verdict stamped with an InputHash", func(it *gotest.T) {
			gotest.Equal(it, 0, run.Exit, "stderr: %s", run.Stderr)
			hashes, _ := verdictHashes(it, run.Stdout)
			gotest.Len(it, hashes, 1)
			gotest.Regexp(it, "^[0-9a-f]{32}$", hashes["fresh/c"])
			_, last := streamEnds(it, run.Stdout)
			gotest.Equal(it, "gotest run", last.Package)
		})
	})
}
