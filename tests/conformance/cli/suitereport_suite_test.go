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
			const one = "PASS exit 0 | tests: 1 passed, 0 failed, 0 skipped"
			for sub, row := range gotest.Each(it, []struct {
				Desc    string
				args    []string
				closing string
			}{
				{Desc: "stdout ends without a newline", args: []string{"../testdata/clireport/nonewline/"}, closing: one},
				{Desc: "os.Stdout is replaced", args: []string{"../testdata/clireport/stdoutgone/"}, closing: one},
				{Desc: "os.Stdout is replaced, under -v", args: []string{"-v", "../testdata/clireport/stdoutgone/"}, closing: one},
				{Desc: "AfterAll prints last", args: []string{"../testdata/clireport/afterall/"}, closing: one},
				{Desc: "the guard prints, then skips", args: []string{"../testdata/clireport/guard/"}, closing: "EMPTY exit 0 | tests: 0 passed, 0 failed, 1 skipped"},
				{Desc: "a fuzz seed prints", args: []string{"../testdata/clireport/seeds/"}, closing: one},
				{Desc: "a TestMain wraps m.Run", args: []string{"../testdata/clireport/testmain/"}, closing: one},
				{Desc: "the run repeats under -count=2", args: []string{"-count=2", "../testdata/clireport/nonewline/"}, closing: "PASS exit 0 | tests: 2 passed, 0 failed, 0 skipped"},
			}) {
				run, err := testkit.RunCLIWithEnv(sub.Context(), ".", env, row.args...)
				gotest.NoError(sub, err)
				gotest.Equal(sub, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
				gotest.NotContains(sub, run.Stderr, "census")
				gotest.Equal(sub, "gotest: "+row.closing+", 0 not run | packages: 1 passed, 0 failed, 0 skipped", lastLine(run.Stderr))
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

func (s *CLISuiteReportTestSuite) TestATestMainThatExitsZeroOverAFailedTest(t *gotest.T) {
	const pkg = "../testdata/clireport/exitzero/"
	dir := t.TempDir()
	text, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(dir, "GOTEST_CI=0"), pkg)
	gotest.NoError(t, err)
	js, err := testkit.RunPackage(t.Context(), t.TempDir(), pkg)
	gotest.NoError(t, err)
	agent, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(dir, "CLAUDECODE=1"), pkg)
	gotest.NoError(t, err)

	t.When("a TestMain calls m.Run and exits 0 over a failed test", func(w *gotest.T) {
		w.It("a text run fails the package and exits 1, saying on stderr that the suite failed and its binary exited 0", func(it *gotest.T) {
			gotest.Equal(it, 1, text.Exit, "stdout: %s\nstderr: %s", text.Stdout, text.Stderr)
			gotest.Regexp(it, `(?m)^FAIL\t\S+/clireport/exitzero\t`, text.Stdout)
			gotest.Contains(it, text.Stderr, "gotest: TestExitZeroTestSuite failed and its binary exited 0: a TestMain must exit with m.Run's result\n")
			gotest.Equal(it, "gotest: FAIL exit 1 | tests: 1 passed, 1 failed, 0 skipped | packages: 0 passed, 1 failed, 0 skipped", lastLine(text.Stderr))
		})
		w.It("a -json run closes the stream with a fail carrying exit code 1 and one package failed", func(it *gotest.T) {
			gotest.Equal(it, 1, js.Exit, "stderr: %s", js.Stderr)
			_, last := streamEnds(it, js.Stdout)
			gotest.Equal(it, "fail", last.Action)
			gotest.NotZero(it, last.Result)
			gotest.Equal(it, 1, last.Result.ExitCode)
			gotest.Equal(it, struct{ Passed, Failed, Skipped int }{0, 1, 0}, last.Result.Packages)
			gotest.Equal(it, struct{ Passed, Failed, Skipped int }{1, 2, 0}, last.Result.Tests)
			gotest.Zero(it, last.Result.NotRun)
		})
		w.It("under agent output the closing line names FAIL and exit 1", func(it *gotest.T) {
			gotest.Equal(it, 1, agent.Exit, "stdout: %s\nstderr: %s", agent.Stdout, agent.Stderr)
			gotest.Regexp(it, `^gotest: FAIL exit 1 \| tests: 1 passed, 1 failed, 0 skipped \| packages: 0 passed, 1 failed, 0 skipped \| rerun: `, lastLine(agent.Stdout))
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
