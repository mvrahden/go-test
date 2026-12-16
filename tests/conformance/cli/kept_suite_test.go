package cli_test

import (
	"os"
	"path/filepath"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CLIKeptVerdictsTestSuite: verdicts are kept by package and input hash
// for every checkout, so --changed forgets no pass a later run did not
// replace, and no pass outranks a later failure.
type CLIKeptVerdictsTestSuite struct{}

func (s *CLIKeptVerdictsTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 2 * time.Minute} // up to four runs of a staged module each
}

const twoUnchanged = "gotest: EMPTY exit 0 | packages: 0 passed, 0 failed, 0 skipped | changed only: 0 ran, 2 unchanged"

func (s *CLIKeptVerdictsTestSuite) TestAfterARunOfOnePackage(t *gotest.T) {
	plain, narrowed := stageInputs(t), stageInputs(t)
	gotest.Equal(t, 0, plain.run(t, "./quiet/", "./beside/").Exit)
	gotest.Equal(t, 0, plain.run(t, "./quiet/").Exit)
	afterPlain := plain.run(t, "--changed", "./quiet/", "./beside/")
	gotest.Equal(t, 0, narrowed.run(t, "./quiet/", "./beside/").Exit)
	gotest.Equal(t, 0, narrowed.run(t, "-run=TestQuietTestSuite", "./quiet/").Exit)
	afterNarrowed := narrowed.run(t, "--changed", "./quiet/", "./beside/")

	t.When("--changed follows a run of two packages, then a plain or a -run run of one of them", func(w *gotest.T) {
		w.It("leaves both out", func(it *gotest.T) {
			gotest.Equal(it, twoUnchanged, lastLine(afterPlain.Stderr), "stderr: %s", afterPlain.Stderr)
			gotest.Equal(it, twoUnchanged, lastLine(afterNarrowed.Stderr), "stderr: %s", afterNarrowed.Stderr)
		})
	})
}

func (s *CLIKeptVerdictsTestSuite) TestASourceChangedAndChangedBack(t *gotest.T) {
	tr := stageInputs(t)
	gotest.Equal(t, 0, tr.run(t, "./quiet/").Exit)
	undo := tr.edit(t, "quiet/quiet_suite_test.go", "\n// edited\n")
	edited := tr.run(t, "--changed", "./quiet/")
	undo()
	reverted := tr.run(t, "--changed", "./quiet/")

	t.When("--changed follows a run, a --changed run after an edit of a package's source, and the edit undone", func(w *gotest.T) {
		w.It("leaves the package out", func(it *gotest.T) {
			gotest.Contains(it, lastLine(edited.Stderr), "| changed only: 1 ran, 0 unchanged")
			gotest.Equal(it, emptyOf1, lastLine(reverted.Stderr), "stderr: %s", reverted.Stderr)
		})
	})
}

func (s *CLIKeptVerdictsTestSuite) TestAnotherCheckout(t *gotest.T) {
	first := stageInputs(t)
	gotest.Equal(t, 0, first.run(t, "./quiet/", "./beside/").Exit)
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	other := freshTree{dir: filepath.Join(t.TempDir(), "inputs"), cache: first.cache}
	gotest.NoError(t, testkit.StageModule(root, filepath.Join("..", "testdata", "inputs"), other.dir))
	changed := other.run(t, "--changed", "./quiet/", "./beside/")

	t.When("--changed is given in another checkout of a module a run passed in", func(w *gotest.T) {
		w.It("leaves its packages out, saying nothing of a record", func(it *gotest.T) {
			gotest.Equal(it, twoUnchanged, lastLine(changed.Stderr), "stderr: %s", changed.Stderr)
			gotest.NotContains(it, changed.Stderr, "is recorded")
		})
	})
}

func (s *CLIKeptVerdictsTestSuite) TestAFailureAfterAPass(t *gotest.T) {
	tr := stageInputs(t)
	gotest.Equal(t, 0, tr.run(t, "./flaky/").Exit)
	// The failure is taken in another checkout, so this one's record still
	// holds the pass.
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	other := freshTree{dir: filepath.Join(t.TempDir(), "inputs"), cache: tr.cache}
	gotest.NoError(t, testkit.StageModule(root, filepath.Join("..", "testdata", "inputs"), other.dir))
	for _, dir := range []string{tr.dir, other.dir} {
		gotest.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(dir), "flaky-marker"), nil, 0o600))
	}
	gotest.Equal(t, 1, other.run(t, "./flaky/").Exit)
	changed := tr.run(t, "--changed", "./flaky/")

	t.When("--changed follows a pass and then a failure of a package whose source and inputs are as they were", func(w *gotest.T) {
		w.It("runs the package again and exits 1", func(it *gotest.T) {
			gotest.Equal(it, 1, changed.Exit, "stderr: %s", changed.Stderr)
			gotest.Equal(it, []string{"inputs/flaky"}, ranOf(changed.Stdout, "inputs/flaky"), "stdout: %s", changed.Stdout)
		})
	})
}
