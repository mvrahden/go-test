package behaviorcount_test

import "github.com/mvrahden/go-test/pkg/gotest"

// BehaviorCountTestSuite holds Its that pass, fail and skip, and a method
// that fails after its Its passed: 6 behaviors passed, 2 failed, 1 skipped.
// With FailFastCountTestSuite the package counts 6 passed, 3 failed and 2
// skipped.
type BehaviorCountTestSuite struct{}

func (s *BehaviorCountTestSuite) TestPasses(t *gotest.T) {
	t.When("it holds", func(w *gotest.T) {
		w.It("passes one", func(it *gotest.T) { gotest.True(it, true) })
		w.It("passes two", func(it *gotest.T) { gotest.True(it, true) })
	})
}

func (s *BehaviorCountTestSuite) TestOneFails(t *gotest.T) {
	t.When("one fails", func(w *gotest.T) {
		w.It("passes", func(it *gotest.T) { gotest.True(it, true) })
		w.It("fails", func(it *gotest.T) { gotest.Fail(it, "deliberate") })
	})
}

func (s *BehaviorCountTestSuite) TestFailsAfter(t *gotest.T) {
	t.It("passes one", func(it *gotest.T) { gotest.True(it, true) })
	t.It("passes two", func(it *gotest.T) { gotest.True(it, true) })
	gotest.Fail(t, "after its Its passed")
}

func (s *BehaviorCountTestSuite) TestSkips(t *gotest.T) {
	t.It("skips", func(it *gotest.T) { it.Skipf("deliberate") })
	t.It("passes", func(it *gotest.T) { gotest.True(it, true) })
}

// FailFastCountTestSuite fails its first method, and FailFast skips the
// second: 1 behavior failed, 1 skipped.
type FailFastCountTestSuite struct{}

func (s *FailFastCountTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{FailFast: true}
}

func (s *FailFastCountTestSuite) TestFails(t *gotest.T) { gotest.Fail(t, "deliberate") }

func (s *FailFastCountTestSuite) TestSkipped(t *gotest.T) { gotest.True(t, true) }
