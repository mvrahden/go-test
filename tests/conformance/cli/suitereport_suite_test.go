package cli_test

import (
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CLISuiteReportTestSuite: a text run counts what each suite process
// reported on its channel, not what its tests printed.
type CLISuiteReportTestSuite struct{}

func (s *CLISuiteReportTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: time.Minute} // up to eight CLI runs in one method
}

func (s *CLISuiteReportTestSuite) TestOutputThatHidesTheResultLine(t *gotest.T) {
	env := inCache(t.TempDir(), "GOTEST_CI=0")
	t.When("a text run's passing suite hides its result line", func(w *gotest.T) {
		w.It("passes each with exit 0 and no census failure", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []flagRow{
				{Desc: "stdout ends without a newline", args: []string{"../testdata/clireport/nonewline/"}},
				{Desc: "os.Stdout is replaced", args: []string{"../testdata/clireport/stdoutgone/"}},
				{Desc: "os.Stdout is replaced, under -v", args: []string{"-v", "../testdata/clireport/stdoutgone/"}},
				{Desc: "AfterAll prints last", args: []string{"../testdata/clireport/afterall/"}},
				{Desc: "the guard prints, then skips", args: []string{"../testdata/clireport/guard/"}},
				{Desc: "a fuzz seed prints", args: []string{"../testdata/clireport/seeds/"}},
				{Desc: "a TestMain wraps m.Run", args: []string{"../testdata/clireport/testmain/"}},
				{Desc: "the run repeats under -count=2", args: []string{"-count=2", "../testdata/clireport/nonewline/"}},
			}) {
				run, err := testkit.RunCLIWithEnv(sub.Context(), ".", env, row.args...)
				gotest.NoError(sub, err)
				gotest.Equal(sub, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
				gotest.NotContains(sub, run.Stderr, "census")
				gotest.Equal(sub, "gotest: PASS exit 0 | packages: 1 passed, 0 failed, 0 skipped", lastLine(run.Stderr))
			}
		})
	})
}

func (s *CLISuiteReportTestSuite) TestAProcessThatEndsBeforeItsFunctionDoes(t *gotest.T) {
	run, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(t.TempDir(), "GOTEST_CI=0"), "../testdata/clireport/earlyexit/")
	gotest.NoError(t, err)
	t.When("a text run's suite process exits 0 from inside its last test", func(w *gotest.T) {
		w.It("fails with exit 2, naming on stderr both of the suite's declared tests as never ran", func(it *gotest.T) {
			gotest.Equal(it, 2, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
			gotest.Regexp(it, `\nFAIL: census: 2 declared test\(s\) never ran\n  \S+/clireport/earlyexit TestEarlyExitTestSuite/TestFirst\n  \S+/clireport/earlyexit TestEarlyExitTestSuite/TestLast\n`, run.Stderr)
		})
	})
}

func (s *CLISuiteReportTestSuite) TestATestThatPrintsTheBinarysWarning(t *gotest.T) {
	run, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(t.TempDir(), "GOTEST_CI=0"), "../testdata/clireport/warning/")
	gotest.NoError(t, err)
	t.When("a passing test prints the testing package's warning that no tests ran on stderr in a text run without a pattern", func(w *gotest.T) {
		w.It("passes with exit 0, never naming the suite as one that ran no tests", func(it *gotest.T) {
			gotest.Equal(it, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
			gotest.NotContains(it, run.Stderr, "ran no tests")
			gotest.NotContains(it, run.Stdout, "[no tests to run]")
			gotest.Regexp(it, `(?m)^ok\s+\S+/clireport/warning\s`, run.Stdout)
		})
	})
}
