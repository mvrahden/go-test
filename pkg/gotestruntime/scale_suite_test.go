package gotestruntime_test

import (
	"bytes"
	"time"

	"github.com/mvrahden/go-test/internal/protocol/sharedwire"
	"github.com/mvrahden/go-test/pkg/gotest"
	"github.com/mvrahden/go-test/pkg/gotestruntime"
)

// ScaleDurationTestSuite: a test's own wall-clock bound scales as the
// harness scales a budget.
// Sequential: each method swaps the package's scale reader.
type ScaleDurationTestSuite struct{}

func (s *ScaleDurationTestSuite) TestScalesAsBudgetsScale(t *gotest.T) {
	restore := gotestruntime.ExportSetTimeoutScale(2.5)
	defer restore()
	t.When("GOTEST_TIMEOUT_SCALE is 2.5", func(w *gotest.T) {
		w.It("multiplies a positive duration", func(it *gotest.T) {
			gotest.Equal(it, 5*time.Second, gotestruntime.ScaleDuration(2*time.Second))
		})
		w.It("leaves zero and negative durations as they are", func(it *gotest.T) {
			gotest.Zero(it, gotestruntime.ScaleDuration(0))
			gotest.Equal(it, gotest.NoDeadline, gotestruntime.ScaleDuration(gotest.NoDeadline))
		})
	})
}

func (s *ScaleDurationTestSuite) TestUnscaledByDefault(t *gotest.T) {
	restore := gotestruntime.ExportSetTimeoutScale(1)
	defer restore()
	t.When("GOTEST_TIMEOUT_SCALE is unset", func(w *gotest.T) {
		w.It("returns the duration unchanged", func(it *gotest.T) {
			gotest.Equal(it, 3*time.Second, gotestruntime.ScaleDuration(3*time.Second))
		})
	})
}

// ScaleAddedBudgetsTestSuite: the scale reaches the budgets the shared
// fixture process adds to what its fixtures declare.
// Sequential: each method swaps the package's scale reader.
type ScaleAddedBudgetsTestSuite struct{}

// reportedTeardown is the teardown budget a shared run of 2s and 3s on the
// 2s one reports under scale f.
func reportedTeardown(t *gotest.T, f float64) string {
	restore := gotestruntime.ExportSetTimeoutScale(f)
	defer restore()
	log := &hookLog{}
	two, three := fx(log, "Two"), fx(log, "Three")
	two.Config, three.Config = timeout(2*time.Second), timeout(3*time.Second)
	three.DependsOn = []string{"p.Two"}
	w := startWire(t, two, three)
	done := w.until(sharedwire.KeyDone)
	w.send(`{"verb":"stop"}`)
	w.wait()
	l, _ := sharedwire.ParseLine([]byte(done[len(done)-1]))
	return l.TeardownBudget
}

// orphanedUnbounded is how long a process whose runner is gone waits under
// scale f for a setup that declared no deadline, and what it says.
func orphanedUnbounded(f float64) orphaned {
	restore := gotestruntime.ExportSetTimeoutScale(f)
	defer restore()
	var out orphaned
	var stderr bytes.Buffer
	out.status = -1
	l := gotestruntime.ExportProcessSharedLifetime(&stderr,
		func(code int) { out.status = code },
		func(d time.Duration) { out.slept = d },
		"DBFixture")
	l.SetupBegins(0, gotestruntime.FixtureSetup{Timeout: gotest.NoDeadline})
	runOrphaned(l, &stderr, &out)
	return out
}

func (s *ScaleAddedBudgetsTestSuite) TestTheTeardownHeadroom(t *gotest.T) {
	t.When("GOTEST_TIMEOUT_SCALE is 0.1", func(w *gotest.T) {
		w.It("reports 3s plus the scaled chain, 0.5s", func(it *gotest.T) {
			gotest.Equal(it, (3500 * time.Millisecond).String(), reportedTeardown(it, 0.1))
		})
	})
	t.When("GOTEST_TIMEOUT_SCALE is 2", func(w *gotest.T) {
		w.It("reports 1m plus the scaled chain, 10s", func(it *gotest.T) {
			gotest.Equal(it, (70 * time.Second).String(), reportedTeardown(it, 2))
		})
	})
	t.When("GOTEST_TIMEOUT_SCALE is unset", func(w *gotest.T) {
		w.It("reports 30s plus the chain, 5s", func(it *gotest.T) {
			gotest.Equal(it, (35 * time.Second).String(), reportedTeardown(it, 1))
		})
	})
}

func (s *ScaleAddedBudgetsTestSuite) TestTheOrphanSetupBound(t *gotest.T) {
	t.When("GOTEST_TIMEOUT_SCALE is 0.1", func(w *gotest.T) {
		w.It("gives a setup without a deadline 12s, and a NoDeadline share stays the unscaled 2m", func(it *gotest.T) {
			out := orphanedUnbounded(0.1)
			gotest.Equal(it, 12*time.Second+2*time.Minute+3*time.Second, out.slept)
			gotest.Contains(it, out.stderr, "was given a fixed 12s, plus teardown budget 2m3s")
		})
	})
	t.When("GOTEST_TIMEOUT_SCALE is unset", func(w *gotest.T) {
		w.It("gives it 2m and adds 30s to the teardown", func(it *gotest.T) {
			out := orphanedUnbounded(1)
			gotest.Equal(it, 2*time.Minute+2*time.Minute+30*time.Second, out.slept)
			gotest.Contains(it, out.stderr, "was given a fixed 2m0s, plus teardown budget 2m30s")
		})
	})
}
