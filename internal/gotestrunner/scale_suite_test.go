package gotestrunner_test

import (
	"context"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ScaleTestSuite: the runner multiplies its own waits by
// GOTEST_TIMEOUT_SCALE, read from its environment and left there.
// Sequential: it sets the process environment.
type ScaleTestSuite struct{}

// under reads GOTEST_TIMEOUT_SCALE afresh as value for the rest of t.
func under(t *gotest.T, value string) (restore func()) {
	t.Setenv("GOTEST_TIMEOUT_SCALE", value)
	return gotestrunner.ExportResetTimeoutScale()
}

func (s *ScaleTestSuite) TestAScaleThatIsANumber(t *gotest.T) {
	for row, c := range gotest.Each(t, []struct {
		Desc  string
		Value string
		In    time.Duration
		Want  time.Duration
	}{
		{Desc: "0.1 shrinks 30s", Value: "0.1", In: 30 * time.Second, Want: 3 * time.Second},
		{Desc: "0.1 shrinks 2m", Value: "0.1", In: 2 * time.Minute, Want: 12 * time.Second},
		{Desc: "2 doubles 30s", Value: "2", In: 30 * time.Second, Want: time.Minute},
		{Desc: "0.1 leaves zero", Value: "0.1", In: 0, Want: 0},
		{Desc: "0.1 leaves a negative duration", Value: "0.1", In: -1, Want: -1},
	}) {
		restore := under(row, c.Value)
		gotest.Equal(row, c.Want, gotestrunner.ExportScaled(c.In))
		gotest.Equal(row, c.Value, os.Getenv("GOTEST_TIMEOUT_SCALE"), "the reader left the scale for the processes the runner starts")
		restore()
	}
}

func (s *ScaleTestSuite) TestAScaleThatIsNoNumber(t *gotest.T) {
	for row, c := range gotest.Each(t, []struct{ Desc, Value string }{
		{Desc: "unset", Value: ""},
		{Desc: "a word", Value: "fast"},
		{Desc: "zero", Value: "0"},
		{Desc: "negative", Value: "-1"},
		{Desc: "past 1e6", Value: "1e7"},
	}) {
		restore := under(row, c.Value)
		gotest.Equal(row, 30*time.Second, gotestrunner.ExportScaled(30*time.Second))
		gotest.Equal(row, c.Value, os.Getenv("GOTEST_TIMEOUT_SCALE"))
		restore()
	}
}

func (s *ScaleTestSuite) TestTheWaitsForAFixtureProcess(t *gotest.T) {
	restore := under(t, "0.1")
	defer restore()
	var err error
	var took time.Duration
	// The bubble's clock: the scaled floor, waited out at once.
	synctest.Test(t.T(), func(*testing.T) {
		proc := gotestrunner.ExportNewSilentProcess()
		began := time.Now()
		err = proc.WaitSetup(context.Background(), 0)
		took = time.Since(began)
	})
	silent := gotestrunner.ExportNewSilentProcess()
	unbounded := gotestrunner.ExportNewSilentProcess()
	gotestrunner.ExportSetTeardownTimeout(unbounded, gotest.NoDeadline)
	flat := gotestrunner.ExportNewSilentProcess()
	gotestrunner.ExportSetTeardownTimeout(flat, 10*time.Second)

	t.When("GOTEST_TIMEOUT_SCALE is 0.1", func(w *gotest.T) {
		w.It("ends the wait for a process that reports nothing after 3s", func(it *gotest.T) {
			timeout := gotest.ErrorAs[*gotestrunner.SetupTimeoutError](it, err)
			gotest.Equal(it, 3*time.Second, timeout.After)
			gotest.Equal(it, 3*time.Second, took)
		})
		w.It("gives a process that reported no teardown budget 12s, or 3s without a deadline", func(it *gotest.T) {
			gotest.Equal(it, 12*time.Second, gotestrunner.ExportTeardownBudget(silent))
			gotest.Equal(it, 3*time.Second, gotestrunner.ExportTeardownBudget(unbounded))
		})
		w.It("leaves a flat --setup-timeout as given", func(it *gotest.T) {
			gotest.Equal(it, 10*time.Second, gotestrunner.ExportTeardownBudget(flat))
		})
		w.It("leaves a stopped process that reported no budget the unscaled 5m30s", func(it *gotest.T) {
			gotest.Equal(it, 5*time.Minute+30*time.Second, gotestrunner.ExportGraceOf(gotestrunner.ProcessConfig{Grace: gotestrunner.GraceBudget}))
		})
	})
}
