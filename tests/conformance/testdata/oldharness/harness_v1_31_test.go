// The harness gotest v1.31.1 generates for OldHarnessTestSuite, kept as it
// wrote it: a runtime must still refuse a suite this harness opens.

package oldharness

import (
	"github.com/mvrahden/go-test/pkg/gotest"
	"github.com/mvrahden/go-test/pkg/gotestruntime"
	"testing"
)

//go:noinline
func ƒƒ_GOTEST_exec(fn gotestruntime.TestCase, t *gotest.T) { fn(t) }

type ƒƒ_GOTEST_OldHarnessTestSuite struct {
	OldHarnessTestSuite
}

func (ts *ƒƒ_GOTEST_OldHarnessTestSuite) BeforeAll(it *gotest.T) {
	ts.OldHarnessTestSuite.BeforeAll(it)
}
func (ts *ƒƒ_GOTEST_OldHarnessTestSuite) AfterAll(it *gotest.T) {
	ts.OldHarnessTestSuite.AfterAll(it)
}
func (ts *ƒƒ_GOTEST_OldHarnessTestSuite) BeforeEach(it *gotest.T) {}
func (ts *ƒƒ_GOTEST_OldHarnessTestSuite) AfterEach(it *gotest.T)  {}

func TestOldHarnessTestSuite(t *testing.T) {
	s := &ƒƒ_GOTEST_OldHarnessTestSuite{}
	ƒcfg := gotest.DefaultSuiteConfig()
	ƒbudget := gotest.SuiteConfig{}

	t.Cleanup(func() {
		gotestruntime.RunTeardown(t, ƒcfg.SetupTimeout, ƒbudget.SetupTimeout, s.AfterAll)
	})
	gotestruntime.RunSetup(t, ƒcfg.SetupTimeout, ƒbudget.SetupTimeout, s.BeforeAll)

	t.Run("TestRuns", func(it *testing.T) {
		ttt := gotestruntime.TestT(it, ƒcfg.Timeout)
		defer s.AfterEach(ttt)
		s.BeforeEach(ttt)
		gotestruntime.RunTest(ttt, ƒbudget.Timeout, func() {
			ƒƒ_GOTEST_exec(s.TestRuns, ttt)
		})
	})
	if ƒcfg.FailFast && t.Failed() {
		return
	}

}
