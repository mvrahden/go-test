package cli_test

import (
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CLICIModeTestSuite: what turns CI mode on without --ci, and what keeps
// it off.
type CLICIModeTestSuite struct{}

func (s *CLICIModeTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 45 * time.Second}
}

const vacuousRefusal = "FAIL: 5 test(s) passed without an assertion"

// under runs the vacuous package as a text run with env set and args first.
func (s *CLICIModeTestSuite) under(t *gotest.T, env []string, args ...string) testkit.Run {
	run, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(t.TempDir(), env...), append(args, vacuousPkg)...)
	gotest.NoError(t, err)
	return run
}

func (s *CLICIModeTestSuite) TestTheCIVariableWithoutTheFlag(t *gotest.T) {
	t.When("a run without --ci holds a test that passed without an assertion", func(w *gotest.T) {
		w.It("fails with exit 1 under CI=true, naming the test on stderr", func(it *gotest.T) {
			run := s.under(it, []string{"CI=true"})
			gotest.Equal(it, 1, run.Exit, "stderr: %s", run.Stderr)
			gotest.Contains(it, run.Stderr, vacuousRefusal)
			gotest.Contains(it, run.Stderr, vacuousTest)
		})
		w.It("fails with exit 1 under GOTEST_CI=1", func(it *gotest.T) {
			run := s.under(it, []string{"GOTEST_CI=1"})
			gotest.Equal(it, 1, run.Exit, "stderr: %s", run.Stderr)
			gotest.Contains(it, run.Stderr, vacuousRefusal)
		})
		w.It("exits 0 under CI=true beside GOTEST_CI=0", func(it *gotest.T) {
			run := s.under(it, []string{"CI=true", "GOTEST_CI=0"})
			gotest.Equal(it, 0, run.Exit, "stderr: %s", run.Stderr)
			gotest.NotContains(it, run.Stderr, vacuousRefusal)
			gotest.Contains(it, run.Stderr, "note: 5 test(s) passed without an assertion")
		})
		w.It("exits 0 under GITHUB_ACTIONS=true alone", func(it *gotest.T) {
			run := s.under(it, []string{"GITHUB_ACTIONS=true"})
			gotest.Equal(it, 0, run.Exit, "stderr: %s", run.Stderr)
			gotest.NotContains(it, run.Stderr, vacuousRefusal)
		})
	})
}

func (s *CLICIModeTestSuite) TestAFocusedMethodUnderTheCIVariable(t *gotest.T) {
	t.When("a run without --ci holds a focused method under CI=true", func(w *gotest.T) {
		w.It("fails with exit 1 before anything runs, naming the method where it is declared", func(it *gotest.T) {
			run, err := testkit.RunCLIWithEnv(it.Context(), ".", inCache(it.TempDir(), "CI=true"), "../testdata/focused/")
			gotest.NoError(it, err)
			gotest.Equal(it, 1, run.Exit, "stderr: %s", run.Stderr)
			gotest.Contains(it, run.Stderr, "FAIL: focus prefix detected")
			gotest.Regexp(it, `focused_suite_test\.go:\d+  FocusedTestSuite\.F_TestOne`, run.Stderr)
			gotest.Empty(it, run.Stdout)
		})
	})
}

func (s *CLICIModeTestSuite) TestTheFlagBesideGOTESTCIOff(t *gotest.T) {
	t.When("--ci runs beside GOTEST_CI=0 a package holding a test that passed without an assertion", func(w *gotest.T) {
		w.It("fails with exit 1, naming the test on stderr under the flag", func(it *gotest.T) {
			run := s.under(it, []string{"GOTEST_CI=0"}, "--ci")
			gotest.Equal(it, 1, run.Exit, "stderr: %s", run.Stderr)
			gotest.Contains(it, run.Stderr, vacuousRefusal)
			gotest.Contains(it, run.Stderr, vacuousTest)
		})
	})
}
