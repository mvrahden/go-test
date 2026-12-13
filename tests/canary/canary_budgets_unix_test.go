//go:build unix

package canary_test //nolint:fail-guard // ring 0: raw checks only, never a gotest assertion

import (
	"slices"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// budgetStopped runs the stopbudget fixture with env, interrupts it once its
// method holds and returns how long the run took to end after that, its exit
// code and the markers. A run still going 90s after the stop is killed.
func (s *CanaryBudgetsTestSuite) budgetStopped(t *gotest.T, env ...string) (took time.Duration, code int, out string, markers []string) {
	return s.budgetStoppedAt(t, "running", 90*time.Second, env...)
}

// budgetStoppedAt is budgetStopped interrupting once marker is marked and
// killing a run still going within after the stop.
func (s *CanaryBudgetsTestSuite) budgetStoppedAt(t *gotest.T, marker string, within time.Duration, env ...string) (took time.Duration, code int, out string, markers []string) {
	r := s.startRun(t, t.TempDir(), env, "-json", "./testdata/stopbudget/")
	if !r.await(90*time.Second, marker) {
		_, _ = r.end(0)
		fatalf(t, "stopbudget: the run never held:\n%s%s", r.stdout.String(), r.stderr.String())
	}
	began := time.Now()
	if err := testkit.Interrupt(r.cmd, r.tree); err != nil {
		_, _ = r.end(0)
		fatalf(t, "stopbudget: signal: %v", err)
	}
	code, markers = r.end(within)
	return time.Since(began), code, r.stdout.String() + r.stderr.String(), markers
}

// A stopped suite that reported a 32s teardown budget, its fixture's 1s
// Timeout and its 1s SetupTimeout with the headroom, and lingers past it is
// killed once that budget is spent, not the default's 5m30s.
func (s *CanaryBudgetsTestSuite) TestAStoppedSuiteIsKilledAtTheBudgetItReported(t *gotest.T) {
	t.AssertsBy(rawCheck)
	took, _, out, markers := s.budgetStopped(t, "STOPBUDGET_LINGER=75s")
	if slices.Contains(markers, "lingered") || took < 30*time.Second || took > 60*time.Second {
		t.Errorf("stopbudget: the suite was not killed at its 32s teardown budget (the run ended %s after the stop, markers %v):\n%s", took, markers, out)
	}
}

// A stopped suite whose reported teardown budget outlasts its 40s linger is
// left to end on its own.
func (s *CanaryBudgetsTestSuite) TestAStoppedSuiteWithinItsBudgetEndsOnItsOwn(t *gotest.T) {
	t.AssertsBy(rawCheck)
	took, _, out, markers := s.budgetStopped(t, "STOPBUDGET_LINGER=40s", "STOPBUDGET_TIMEOUT=2m")
	if !slices.Contains(markers, "lingered") {
		t.Errorf("stopbudget: the suite was killed before its teardown budget was spent (the run ended %s after the stop, markers %v):\n%s", took, markers, out)
	}
}

// Under GOTEST_TIMEOUT_SCALE=0.1 a stopped suite whose fixture and setup
// declare 1s reports 3.2s, the scaled 30s headroom included, and is killed
// before its 20s linger ends.
func (s *CanaryBudgetsTestSuite) TestTheScaleReachesTheSuiteHeadroom(t *gotest.T) {
	t.AssertsBy(rawCheck)
	took, _, out, markers := s.budgetStopped(t, "GOTEST_TIMEOUT_SCALE=0.1", "STOPBUDGET_LINGER=20s")
	if slices.Contains(markers, "lingered") || took < 3*time.Second || took > 15*time.Second {
		t.Errorf("stopbudget: the suite was not killed at its scaled 3.2s teardown budget (the run ended %s after the stop, markers %v):\n%s", took, markers, out)
	}
}

// Under GOTEST_TIMEOUT_SCALE=0.1 a suite stopped during a fixture setup that
// froze its process has already reported its 5.1s teardown budget: it is
// killed once that has passed, not after the 5m30s fallback.
func (s *CanaryBudgetsTestSuite) TestAStopDuringAFrozenSetupIsBoundedByTheBudget(t *gotest.T) {
	t.AssertsBy(rawCheck)
	took, code, out, markers := s.budgetStoppedAt(t, "setting up", 40*time.Second, "GOTEST_TIMEOUT_SCALE=0.1", "STOPBUDGET_SETUP=freeze", "STOPBUDGET_TIMEOUT=20s")
	if code != 130 || took < 5*time.Second || took > 25*time.Second {
		t.Errorf("stopbudget: the suite frozen in its setup was not killed at its 5.1s teardown budget (exit %d, the run ended %s after the stop, markers %v):\n%s", code, took, markers, out)
	}
}

// Under GOTEST_TIMEOUT_SCALE=0.1 a suite stopped during a fixture setup that
// ignores its context for 60s stops waiting for it within its 5.1s teardown
// budget, saying so, not after 2m.
func (s *CanaryBudgetsTestSuite) TestAStopDuringAHungSetupEndsWithinTheBudget(t *gotest.T) {
	t.AssertsBy(rawCheck)
	took, code, out, markers := s.budgetStoppedAt(t, "setting up", 40*time.Second, "GOTEST_TIMEOUT_SCALE=0.1", "STOPBUDGET_SETUP=60s", "STOPBUDGET_TIMEOUT=20s")
	if !strings.Contains(out, "the run did not stop within its budget") || code != 130 || took > 25*time.Second {
		t.Errorf("stopbudget: the suite did not stop waiting for its hung setup within its 5.1s teardown budget (exit %d, the run ended %s after the stop, markers %v):\n%s", code, took, markers, out)
	}
}
