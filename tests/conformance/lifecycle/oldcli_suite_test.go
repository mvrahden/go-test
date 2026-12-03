package lifecycle_test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// OlderCLITestSuite: a suite process an older gotest CLI started, told by
// the variables that CLI sets and by the channel it does not pass, fails
// each suite before its BeforeAll. v1.18 to v1.31 wrote the harness
// oldharness keeps; v1.32 on, one like this CLI generates for oldcli.
type OlderCLITestSuite struct {
	staged string // a module holding oldharness, and oldcli with its harness generated
}

func (s *OlderCLITestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: time.Minute, SetupTimeout: time.Minute}
}

func (s *OlderCLITestSuite) BeforeAll(t *gotest.T) {
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	s.staged = t.TempDir()
	for _, pkg := range []string{"oldcli", "oldharness"} {
		_, err = testkit.StagePackage(root, filepath.Join("..", "testdata", pkg), s.staged, "example.com/oldcli")
		gotest.NoError(t, err)
	}
	run, err := testkit.RunCLI(t.Context(), s.staged, "generate", "./oldcli/")
	gotest.NoError(t, err)
	gotest.Equal(t, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
	// Without an older CLI's variable the suite runs and marks: the empty
	// markers below say BeforeAll did not run, not that marking is broken.
	plain := s.goTest(t, "oldcli")
	gotest.Equal(t, 0, plain.exit, plain.out)
	gotest.Equal(t, []string{"BeforeAll", "TestRuns"}, plain.markers)
	plain = s.goTest(t, "oldharness")
	gotest.Equal(t, 0, plain.exit, plain.out)
	gotest.Equal(t, []string{"BeforeAll", "TestRuns", "AfterAll"}, plain.markers)
}

func (s *OlderCLITestSuite) AfterAll(t *gotest.T) {}

// oldRun is a plain go test run of a staged package, as an older CLI starts it.
type oldRun struct {
	exit    int
	out     string
	markers []string
}

// goTest runs pkg's test binary under plain go test, with no channel and
// env on top, and reads back the markers it left.
func (s *OlderCLITestSuite) goTest(t *gotest.T, pkg string, env ...string) oldRun {
	markerDir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v", "./"+pkg+"/") //nolint:gosec // G204: a testdata package of this suite
	cmd.Dir = s.staged
	cmd.Env = testkit.ChildEnv(markerDir, env...)
	out, err := cmd.CombinedOutput()
	r := oldRun{out: string(out)}
	if err != nil {
		var exitErr *exec.ExitError
		gotest.True(t, errors.As(err, &exitErr), "go test: %v", err)
		r.exit = exitErr.ExitCode()
	}
	r.markers, err = testkit.ReadMarkers(filepath.Join(markerDir, "markers"))
	gotest.NoError(t, err)
	return r
}

func (s *OlderCLITestSuite) TestACLIThatNamesATeardownBudgetFile(t *gotest.T) {
	r := s.goTest(t, "oldharness", "GOTEST_TEARDOWN_BUDGET_FILE="+filepath.Join(t.TempDir(), "budget"))
	t.When("a suite is started with a teardown budget file named and no channel, as gotest v1.18 to v1.31 starts it", func(w *gotest.T) {
		w.It("fails as it starts, before its BeforeAll runs", func(it *gotest.T) {
			gotest.Equal(it, 1, r.exit, r.out)
			gotest.Contains(it, r.out, "--- FAIL: TestOldHarnessTestSuite")
			gotest.Empty(it, r.markers, "neither BeforeAll, the method nor AfterAll runs")
		})
		w.It("names the runtime's version and go tool gotest", func(it *gotest.T) {
			// Under a replace the build names no version: the runtime is this tree.
			gotest.Contains(it, r.out, "gotest: this runtime (this tree) is newer than the gotest CLI running it; run go tool gotest")
		})
	})
}

func (s *OlderCLITestSuite) TestACLIThatNamesAStopFile(t *gotest.T) {
	r := s.goTest(t, "oldcli", "GOTEST_STOP_FILE="+filepath.Join(t.TempDir(), "stop"))
	t.When("a suite is started with a stop file named and no channel, as gotest v1.32 to v1.37 starts it", func(w *gotest.T) {
		w.It("fails as it starts, before its BeforeAll runs", func(it *gotest.T) {
			gotest.Equal(it, 1, r.exit, r.out)
			gotest.Contains(it, r.out, "--- FAIL: TestOldCLITestSuite")
			gotest.Empty(it, r.markers)
		})
	})
}
