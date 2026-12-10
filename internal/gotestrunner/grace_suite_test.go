package gotestrunner_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// GraceTestSuite: the grace a stopped process gets follows the teardown
// budgets it reports, on the bubble's clock.
type GraceTestSuite struct{}

func (s *GraceTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

// Each row reports Before, stops 1s later, and reports Later At after the
// stop; a zero budget is no report. The fallback is 5s.
func (s *GraceTestSuite) TestTheGraceFollowsTheBudget(t *gotest.T) {
	type row struct {
		Desc              string
		Before, Later, At time.Duration
		Given             time.Duration
	}
	rows := []row{
		{Desc: "no budget reported keeps the fallback", Given: 5 * time.Second},
		{Desc: "a budget reported before the stop runs from the stop", Before: 2 * time.Second, Given: 2 * time.Second},
		{Desc: "a budget reported after the stop runs from its report", Later: 500 * time.Millisecond, At: 300 * time.Millisecond, Given: 800 * time.Millisecond},
		{Desc: "a shorter budget moves the end earlier", Before: 2 * time.Second, Later: 500 * time.Millisecond, At: 300 * time.Millisecond, Given: 800 * time.Millisecond},
		{Desc: "a longer budget moves the end later", Before: 500 * time.Millisecond, Later: 2 * time.Second, At: 300 * time.Millisecond, Given: 2300 * time.Millisecond},
		{Desc: "the same budget again gives no more time", Before: time.Second, Later: time.Second, At: 300 * time.Millisecond, Given: time.Second},
		{Desc: "a budget after the grace ended changes nothing", Before: 500 * time.Millisecond, Later: 10 * time.Second, At: time.Second, Given: 500 * time.Millisecond},
	}
	for t, r := range gotest.Each(t, rows) {
		var expired bool
		var given, took time.Duration
		synctest.Test(t.T(), func(*testing.T) {
			var report gotestrunner.ExportTeardownReport
			gotestrunner.ExportReport(&report, r.Before)
			time.Sleep(time.Second)
			reported := make(chan struct{})
			go func() {
				defer close(reported)
				time.Sleep(r.At)
				gotestrunner.ExportReport(&report, r.Later)
			}()
			began := time.Now()
			expired, given = gotestrunner.ExportAwaitGrace(&report, 5*time.Second, nil)
			took = time.Since(began)
			<-reported
		})
		gotest.True(t, expired)
		gotest.Equal(t, r.Given, given)
		gotest.Equal(t, r.Given, took)
	}
}

func (s *GraceTestSuite) TestAProcessThatExitsWithinTheGrace(t *gotest.T) {
	var expired bool
	var took time.Duration
	synctest.Test(t.T(), func(*testing.T) {
		var report gotestrunner.ExportTeardownReport
		gotestrunner.ExportReport(&report, 2*time.Second)
		done := make(chan struct{})
		time.AfterFunc(300*time.Millisecond, func() { close(done) })
		began := time.Now()
		expired, _ = gotestrunner.ExportAwaitGrace(&report, 5*time.Second, done)
		took = time.Since(began)
	})

	t.When("the process exits before its grace ends", func(w *gotest.T) {
		w.It("the wait ends with it, nothing expired", func(it *gotest.T) {
			gotest.False(it, expired)
			gotest.Equal(it, 300*time.Millisecond, took)
		})
	})
}
