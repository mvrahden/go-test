package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CLIBehaviorsTestSuite: a run counts the tests that had no tests of their
// own, in a -json and a text run alike.
type CLIBehaviorsTestSuite struct{}

func (s *CLIBehaviorsTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: time.Minute} // up to two CLI runs in one method
}

type tally = struct{ Passed, Failed, Skipped int }

// closingResult is the Result the stream of run closes with.
func closingResult(t *gotest.T, run *testkit.Run) (tests, behaviors *tally) {
	_, last := streamEnds(t, run.Stdout)
	gotest.NotZero(t, last.Result, "stdout: %s", run.Stdout)
	return &last.Result.Tests, last.Result.Behaviors
}

// recordedResult is the Result of the record a run left in cache.
func recordedResult(t *gotest.T, cache string) (raw map[string]json.RawMessage, behaviors *tally) {
	records, err := filepath.Glob(filepath.Join(cache, "runs", "*", "last.json"))
	gotest.NoError(t, err)
	gotest.Len(t, records, 1)
	data, err := os.ReadFile(records[0])
	gotest.NoError(t, err)
	var rec struct{ Result map[string]json.RawMessage }
	gotest.NoError(t, json.Unmarshal(data, &rec))
	if b, ok := rec.Result["Behaviors"]; ok {
		behaviors = new(tally)
		gotest.NoError(t, json.Unmarshal(b, behaviors))
	}
	return rec.Result, behaviors
}

func (s *CLIBehaviorsTestSuite) TestAFailingIt(t *gotest.T) {
	run, err := testkit.RunPackage(t.Context(), t.TempDir(), "../testdata/behaviorcount/", "-run", "TestBehaviorCountTestSuite/TestOneFails")
	gotest.NoError(t, err)
	gotest.Equal(t, 1, run.Exit, "stderr: %s", run.Stderr)
	tests, behaviors := closingResult(t, &run)

	t.When("a -json run of a method with one When and two Its ends, one It failing", func(w *gotest.T) {
		w.It("closes the stream counting one behavior passed and one failed", func(it *gotest.T) {
			gotest.Equal(it, &tally{1, 1, 0}, behaviors)
		})
		w.It("four tests failed", func(it *gotest.T) {
			gotest.Equal(it, tally{1, 4, 0}, *tests)
		})
	})
}

func (s *CLIBehaviorsTestSuite) TestAMethodThatFailsAfterItsIts(t *gotest.T) {
	run, err := testkit.RunPackage(t.Context(), t.TempDir(), "../testdata/behaviorcount/", "-run", "TestBehaviorCountTestSuite/TestFailsAfter")
	gotest.NoError(t, err)
	gotest.Equal(t, 1, run.Exit, "stderr: %s", run.Stderr)
	_, behaviors := closingResult(t, &run)

	t.When("a -json run's method fails after its two Its passed", func(w *gotest.T) {
		w.It("counts the method as one failed behavior beside the two passed", func(it *gotest.T) {
			gotest.Equal(it, &tally{2, 1, 0}, behaviors)
		})
	})
}

func (s *CLIBehaviorsTestSuite) TestARunGivenCount2(t *gotest.T) {
	run, err := testkit.RunPackage(t.Context(), t.TempDir(), "../testdata/behaviorcount/", "-count=2", "-run", "TestBehaviorCountTestSuite/TestPasses")
	gotest.NoError(t, err)
	gotest.Equal(t, 0, run.Exit, "stderr: %s", run.Stderr)
	tests, behaviors := closingResult(t, &run)

	t.When("a -json run of a method with one When and two Its is given -count=2", func(w *gotest.T) {
		w.It("counts each It twice and no When, method or suite", func(it *gotest.T) {
			gotest.Equal(it, tally{10, 0, 0}, *tests)
			gotest.Equal(it, &tally{4, 0, 0}, behaviors)
		})
	})
}

func (s *CLIBehaviorsTestSuite) TestAMethodTheCensusFindsWithoutAVerdict(t *gotest.T) {
	run, err := testkit.RunPackage(t.Context(), t.TempDir(), "../testdata/behaviorcountexit/")
	gotest.NoError(t, err)
	gotest.Equal(t, 2, run.Exit, "stderr: %s", run.Stderr)
	_, last := streamEnds(t, run.Stdout)
	gotest.NotZero(t, last.Result, "stdout: %s", run.Stdout)

	t.When("a -json run's suite process exits 0 inside a method after one of its Its failed", func(w *gotest.T) {
		w.It("counts the It and the method as two failed behaviors, the method not run", func(it *gotest.T) {
			gotest.Equal(it, &tally{0, 2, 0}, last.Result.Behaviors)
			gotest.NotZero(it, last.Result.NotRun)
			gotest.Equal(it, 1, *last.Result.NotRun)
		})
	})
}

func (s *CLIBehaviorsTestSuite) TestATextAndAJSONRunOfOneSuite(t *gotest.T) {
	stream, err := testkit.RunPackage(t.Context(), t.TempDir(), "../testdata/behaviorcount/")
	gotest.NoError(t, err)
	gotest.Equal(t, 1, stream.Exit, "stderr: %s", stream.Stderr)
	cache := t.TempDir()
	text, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(cache, "GOTEST_AGENT=0"), "../testdata/behaviorcount/")
	gotest.NoError(t, err)
	gotest.Equal(t, 1, text.Exit, "stderr: %s", text.Stderr)
	_, streamed := closingResult(t, &stream)
	_, recorded := recordedResult(t, cache)

	t.When("a text and a -json run of a package whose Its pass, fail and skip, and whose FailFast suite skips a method, end", func(w *gotest.T) {
		w.It("both count 6 behaviors passed, 3 failed and 2 skipped", func(it *gotest.T) {
			gotest.Equal(it, &tally{6, 3, 2}, streamed)
			gotest.Equal(it, &tally{6, 3, 2}, recorded)
		})
	})
}

func (s *CLIBehaviorsTestSuite) TestSubtestsStartedThroughTheTestingT(t *gotest.T) {
	stream, err := testkit.RunPackage(t.Context(), t.TempDir(), "../testdata/behaviorcountraw/")
	gotest.NoError(t, err)
	gotest.Equal(t, 0, stream.Exit, "stderr: %s", stream.Stderr)
	cache := t.TempDir()
	text, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(cache, "GOTEST_AGENT=0"), "../testdata/behaviorcountraw/")
	gotest.NoError(t, err)
	gotest.Equal(t, 0, text.Exit, "stderr: %s", text.Stderr)
	_, streamed := closingResult(t, &stream)
	_, recorded := recordedResult(t, cache)

	t.When("a text and a -json run of a suite whose method runs two passing subtests through t.T().Run end", func(w *gotest.T) {
		w.It("the -json run counts both subtests and the text run neither", func(it *gotest.T) {
			gotest.Equal(it, &tally{3, 0, 0}, streamed)
			gotest.Equal(it, &tally{1, 0, 0}, recorded)
		})
	})
}

func (s *CLIBehaviorsTestSuite) TestFuzzTargetsThatReplayInputs(t *gotest.T) {
	run, err := testkit.RunPackage(t.Context(), t.TempDir(), "../testdata/behaviorcountfuzz/")
	gotest.NoError(t, err)
	gotest.Equal(t, 1, run.Exit, "stderr: %s", run.Stderr)
	tests, behaviors := closingResult(t, &run)

	t.When("a -json run of a test beside two fuzz targets ends, one replaying four passing inputs, the other three of which two fail", func(w *gotest.T) {
		w.It("counts each target as one behavior, 2 passed and 1 failed", func(it *gotest.T) {
			gotest.Equal(it, &tally{2, 1, 0}, behaviors)
		})
		w.It("12 tests passed and 3 failed", func(it *gotest.T) {
			gotest.Equal(it, tally{12, 3, 0}, *tests)
		})
	})
}

func (s *CLIBehaviorsTestSuite) TestATextAndAJSONRunOfFuzzTargets(t *gotest.T) {
	stream, err := testkit.RunPackage(t.Context(), t.TempDir(), "../testdata/behaviorcountfuzz/")
	gotest.NoError(t, err)
	gotest.Equal(t, 1, stream.Exit, "stderr: %s", stream.Stderr)
	cache := t.TempDir()
	text, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(cache, "GOTEST_AGENT=0"), "../testdata/behaviorcountfuzz/")
	gotest.NoError(t, err)
	gotest.Equal(t, 1, text.Exit, "stderr: %s", text.Stderr)
	_, streamed := closingResult(t, &stream)
	_, recorded := recordedResult(t, cache)

	t.When("a text and a -json run of a test beside two fuzz targets end, one replaying four passing inputs, the other three of which two fail", func(w *gotest.T) {
		w.It("both count 2 behaviors passed and 1 failed", func(it *gotest.T) {
			gotest.Equal(it, &tally{2, 1, 0}, streamed)
			gotest.Equal(it, &tally{2, 1, 0}, recorded)
		})
	})
}
