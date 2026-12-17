package lifecycle_test

import (
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ScaledBudgetTestSuite: GOTEST_TIMEOUT_SCALE multiplies the budgets gotest
// adds, in the fixture process and in the runner alike.
type ScaledBudgetTestSuite struct{}

// SuiteConfig: the scale-2 run waits out a 1m2s teardown budget after its
// build; twice that.
func (s *ScaledBudgetTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 3 * time.Minute}
}

func (s *ScaledBudgetTestSuite) TestATeardownBudgetUnderAScaleBelowOne(t *gotest.T) {
	run, err := testkit.RunPackageWithEnv(t.Context(), t.TempDir(),
		[]string{"GOTEST_TIMEOUT_SCALE=0.1", "SCALEDBUDGET_TIMEOUT=20s", "SCALEDBUDGET_HANG=1"}, "../testdata/scaledbudget/", testkit.SetupAllowance)
	gotest.NoError(t, err)
	t.When("GOTEST_TIMEOUT_SCALE is 0.1 and a shared fixture declaring a 20s Timeout is resident and its AfterAll never returns", func(w *gotest.T) {
		w.It("its process is force-killed after 3s plus the fixture's 2s, 5s, and the run fails", func(it *gotest.T) {
			gotest.Regexp(it, `shared fixture teardown was force-killed after 5s\b`, run.Stderr)
			gotest.Equal(it, 1, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		})
	})
}

func (s *ScaledBudgetTestSuite) TestATeardownBudgetUnderAScaleAboveOne(t *gotest.T) {
	run, err := testkit.RunPackageWithEnv(t.Context(), t.TempDir(),
		[]string{"GOTEST_TIMEOUT_SCALE=2", "SCALEDBUDGET_HANG=1"}, "../testdata/scaledbudget/")
	gotest.NoError(t, err)
	t.When("GOTEST_TIMEOUT_SCALE is 2 and a shared fixture declaring a 1s Timeout is resident and its AfterAll never returns", func(w *gotest.T) {
		w.It("its process is force-killed after 1m plus the fixture's 2s, 1m2s, and the run fails", func(it *gotest.T) {
			gotest.Regexp(it, `shared fixture teardown was force-killed after 1m2s\b`, run.Stderr)
			gotest.Equal(it, 1, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		})
	})
}

func (s *ScaledBudgetTestSuite) TestTheWaitForAFixtureProcessThatReportedNothing(t *gotest.T) {
	run, err := testkit.RunPackageWithEnv(t.Context(), t.TempDir(),
		[]string{"GOTEST_TIMEOUT_SCALE=0.1", "SCALEDBUDGET_QUIET=5s"}, "../testdata/scaledbudget/")
	gotest.NoError(t, err)
	t.When("GOTEST_TIMEOUT_SCALE is 0.1 and a shared fixture process reports no budget for 5s", func(w *gotest.T) {
		w.It("the run fails, saying the setup timed out after 3s", func(it *gotest.T) {
			gotest.Regexp(it, `shared fixture setup timed out after 3s\b`, run.Stdout+run.Stderr)
			gotest.Equal(it, 1, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		})
	})
}
