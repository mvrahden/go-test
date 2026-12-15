package lint_test

import (
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// LinterHelpersTestSuite: a rule judges what a helper of the suite's module
// does as the suite method's own, in its package and across packages.
type LinterHelpersTestSuite struct{}

func (s *LinterHelpersTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second}
}

const (
	helperReachPkg = "../testdata/linthelperreach/"
	reachFile      = "reach_suite_test.go:"
)

func (s *LinterHelpersTestSuite) TestCleanupInAnotherPackage(t *gotest.T) {
	t.When("a suite method hands its t to a helper of another package of its module that registers a Cleanup through t.T()", func(w *gotest.T) {
		w.It("suite-lifecycle reports the call to the helper, naming it and the line of the Cleanup", func(it *gotest.T) {
			got := ruleFindings(it, ".", helperReachPkg)
			const msg = ": use AfterEach or AfterAll for cleanup — T.Cleanup bypasses suite lifecycle; reached through helpers.RegisterCleanup at helpers.go:12"
			gotest.Contains(it, got, "suite-lifecycle "+reachFile+"15:56"+msg)
			// Handed an It callback's T.
			gotest.Contains(it, got, "suite-lifecycle "+reachFile+"223:41"+msg)
		})
		w.It("a nolint comment on the Cleanup in the helper's package leaves the call unreported", func(it *gotest.T) {
			gotest.Empty(it, findingsAt(ruleFindings(it, ".", helperReachPkg), reachFile+"17:"))
		})
	})
}

func (s *LinterHelpersTestSuite) TestTBHelper(t *gotest.T) {
	t.When("a suite method hands t.T() to a helper that takes a testing.TB and registers a Cleanup on it", func(w *gotest.T) {
		w.It("suite-lifecycle reports the Cleanup", func(it *gotest.T) {
			gotest.Contains(it, ruleFindings(it, ".", helperReachPkg),
				"suite-lifecycle "+reachFile+"21:33: use AfterEach or AfterAll for cleanup — T.Cleanup bypasses suite lifecycle")
		})
	})
}

func (s *LinterHelpersTestSuite) TestLongChain(t *gotest.T) {
	t.When("suite methods each reach a Cleanup through twelve helpers", func(w *gotest.T) {
		w.It("suite-lifecycle reports every Cleanup", func(it *gotest.T) {
			got := ruleFindings(it, ".", helperReachPkg)
			for _, line := range []string{"57", "81", "105", "129"} {
				gotest.Contains(it, got, "suite-lifecycle "+reachFile+line+":26: use AfterEach or AfterAll for cleanup — T.Cleanup bypasses suite lifecycle")
			}
		})
	})
}

func (s *LinterHelpersTestSuite) TestAssertionsAndSeeds(t *gotest.T) {
	t.When("a fuzz target seeds and its callback asserts through helpers of its package and of another package of its module", func(w *gotest.T) {
		w.It("fuzz-no-oracle and fuzz-seed stay silent", func(it *gotest.T) {
			got := ruleFindings(it, ".", helperReachPkg)
			gotest.Empty(it, findingsOf(got, "fuzz-seed "))
			// FuzzLocal's and FuzzImported's callbacks.
			for _, line := range []string{"135", "140"} {
				gotest.Empty(it, findingsAt(findingsOf(got, "fuzz-no-oracle "), reachFile+line+":"), "line %s", line)
			}
		})
		w.It("fuzz-no-oracle still reports a callback whose helper asserts nothing", func(it *gotest.T) {
			gotest.Equal(it, []string{
				"fuzz-no-oracle " + reachFile + "145:2: fuzz target FuzzHelpersTestSuite.FuzzNoAssert only detects panics — assert a property (round-trip, idempotence, no-crash-plus-invariant)",
			}, findingsOf(ruleFindings(it, ".", helperReachPkg), "fuzz-no-oracle "))
		})
	})
}

func (s *LinterHelpersTestSuite) TestFunctionValue(t *gotest.T) {
	t.When("a fuzz callback hands its t to a function value", func(w *gotest.T) {
		w.It("fuzz-no-oracle stays silent", func(it *gotest.T) {
			gotest.Empty(it, findingsAt(findingsOf(ruleFindings(it, ".", helperReachPkg), "fuzz-no-oracle "), reachFile+"159:"))
		})
	})
}

func (s *LinterHelpersTestSuite) TestClockInAHelper(t *gotest.T) {
	t.When("a fuzz target reads the clock two calls deep in its package and through a helper of another package of its module", func(w *gotest.T) {
		w.It("fuzz-determinism reports the read in its package where it stands and the other at the call that leaves the package", func(it *gotest.T) {
			const msg = ": fuzz target FuzzHelpersTestSuite.FuzzClock reads nondeterministic state (time.Now) — corpus replay and coverage guidance degrade"
			gotest.ElementsMatch(it, []string{
				"fuzz-determinism " + reachFile + "152:7" + msg + "; reached through helpers.Stamp at helpers.go:27",
				"fuzz-determinism " + reachFile + "173:32" + msg,
			}, findingsOf(ruleFindings(it, ".", helperReachPkg), "fuzz-determinism "))
		})
	})
}

func (s *LinterHelpersTestSuite) TestIOInAHooksHelper(t *gotest.T) {
	t.When("a fuzzing suite's BeforeEach opens a file two calls deep", func(w *gotest.T) {
		w.It("fuzz-hook-io reports the open", func(it *gotest.T) {
			gotest.Contains(it, ruleFindings(it, ".", helperReachPkg),
				"fuzz-hook-io "+reachFile+"186:27: HookIOTestSuite.BeforeEach replays around every fuzz execution of this suite — os.Open here throttles the fuzzer to IO speed; move it to BeforeAll/AfterAll or a shared fixture")
		})
	})
}

func (s *LinterHelpersTestSuite) TestWaitAndFixtureReadInAHelper(t *gotest.T) {
	t.When("a benchmark's measured loop calls a helper that sleeps and a suite method that reads a fixture field", func(w *gotest.T) {
		w.It("bench-wait reports the sleep and bench-fixture-io reports the benchmark", func(it *gotest.T) {
			got := ruleFindings(it, ".", helperReachPkg)
			gotest.Contains(it, got, "bench-wait "+reachFile+"205:17: benchmark BenchHelpersTestSuite.BenchmarkLoop calls time.Sleep inside the measured loop — this times the wait, not the code; move it outside the loop")
			gotest.Contains(it, got, "bench-fixture-io "+reachFile+"192:1: benchmark BenchHelpersTestSuite.BenchmarkLoop reads fixture-backed state s.Store inside the measured loop — hoist the read above the loop, or you are timing whatever backs the fixture")
		})
		w.It("bench-wait leaves unreported a wait in the code under test and one in a goroutine", func(it *gotest.T) {
			got := ruleFindings(it, ".", helperReachPkg)
			gotest.Len(it, findingsOf(got, "bench-wait "), 1)
			gotest.Empty(it, findingsAt(got, "code.go:"))
		})
	})
}

func (s *LinterHelpersTestSuite) TestHookCalledByAHelper(t *gotest.T) {
	t.When("a suite method hands a fixture it holds to a helper that calls the fixture's BeforeEach", func(w *gotest.T) {
		w.It("fixture-hook-call reports the call in the helper", func(it *gotest.T) {
			gotest.Contains(it, ruleFindings(it, ".", helperReachPkg),
				"fixture-hook-call "+reachFile+"213:33: BeforeEach is called by the harness; calling it here runs it twice")
		})
	})
}

func (s *LinterHelpersTestSuite) TestSharedFixtureReadByAHelper(t *gotest.T) {
	t.When("a suite method calls a helper that reads a package variable holding a shared fixture the suite never declared", func(w *gotest.T) {
		w.It("shared-fixture-undeclared reports the read in the helper", func(it *gotest.T) {
			gotest.Contains(it, ruleFindings(it, ".", helperReachPkg),
				"shared-fixture-undeclared "+reachFile+"219:24: suite SharedTestSuite uses *CacheSharedFixture without declaring it — window scheduling starts only declared fixtures, so it may be absent (never started, or already released); declare a pointer field for it or reach it through a declared fixture")
		})
	})
}

func (s *LinterHelpersTestSuite) TestHelperOfAnotherPackageThatNeverLoops(t *gotest.T) {
	t.When("a benchmark hands its b to a helper of another package of its module that never loops", func(w *gotest.T) {
		w.It("bench-loop reports the benchmark", func(it *gotest.T) {
			gotest.Equal(it, []string{
				"bench-loop " + reachFile + "201:1: benchmark BenchHelpersTestSuite.BenchmarkImported never calls b.Loop() — nothing is measured",
			}, findingsOf(ruleFindings(it, ".", helperReachPkg), "bench-loop "))
		})
	})
}
