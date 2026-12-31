package cli_test

import (
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type CLIVerificationTestSuite struct{}

func (*CLIVerificationTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 2 * time.Minute}
}

func verificationRun(t *gotest.T, exit int, args ...string) testkit.Run {
	run, err := testkit.RunCLIWithEnv(t.Context(), ".", []string{"GOTEST_CI=0", "GOTEST_AGENT=0"}, append(args, "../testdata/verification/")...)
	gotest.NoError(t, err)
	gotest.Equal(t, exit, run.Exit, "args %v: %s %s", args, run.Stdout, run.Stderr)
	return run
}

const cartPath = "TestCartTestSuite/TestAdd/one_item/"

func (*CLIVerificationTestSuite) TestUnmatched(t *gotest.T) {
	t.When("a positive pattern names a missing method, a missing outcome or a path below an actual leaf", func(w *gotest.T) {
		w.It("all run views reject the match without crediting its ancestors", func(it *gotest.T) {
			for _, args := range [][]string{{"-run=Cart/Absent"}, {"--agent", "-run=" + cartPath + "missing"}, {"summary", "-run=" + cartPath + "quantity/extra"}, {"spec", "-run=" + cartPath + "missing"}} {
				run := verificationRun(it, 2, args...)
				gotest.Contains(it, run.Stderr, "NO MATCH")
				gotest.NotContains(it, run.Stdout, "2 passed")
			}
		})
		w.It("replay preserves the unmet request and the raw Go verdicts", func(it *gotest.T) {
			run := verificationRun(it, 2, "-json", "--live", "-run="+cartPath+"missing")
			raw, behaviors := closingResult(it, &run)
			gotest.Equal(it, 4, raw.Passed)
			gotest.Equal(it, &tally{}, behaviors)
			gotest.Contains(it, run.Stdout, `"Status":"no-match"`)
			for _, cmd := range []string{"spec", "summary"} {
				replay := replayStream(it, run.Stdout, cmd)
				gotest.Equal(it, 2, replay.Exit)
				gotest.Contains(it, replay.Stdout, "NO MATCH")
			}
		})
	})
}
func (*CLIVerificationTestSuite) TestTwin(t *gotest.T) {
	t.When("only one of two same-named suite wrappers contains a requested method", func(w *gotest.T) {
		w.It("the successful wrapper without a matching child contributes no behavior in any view", func(it *gotest.T) {
			const filter = "-run=Cart/TestAdd"
			run := verificationRun(it, 0, "-json", filter)
			raw, behaviors := closingResult(it, &run)
			gotest.Equal(it, 6, raw.Passed)
			gotest.Equal(it, &tally{Passed: 2}, behaviors)
			gotest.Contains(it, verificationRun(it, 0, "--agent", filter).Stdout, "tests: 2 passed")
			gotest.Contains(it, verificationRun(it, 0, "spec", filter).Stdout, "2 behaviors: 2 passed")
			gotest.Contains(it, verificationRun(it, 0, "summary", filter).Stdout, "2 tests passed")
		})
		w.It("deliberate exclusions and zero repetitions still allow empty runs", func(it *gotest.T) {
			excluded := verificationRun(it, 0, "-json", "-run=Cart/TestAdd", "-skip=Cart/TestAdd/one_item/.")
			_, counts := closingResult(it, &excluded)
			gotest.Equal(it, &tally{}, counts)
			for _, arg := range []string{"-skip=.", "-count=0"} {
				run := verificationRun(it, 0, arg, "-run=Cart")
				gotest.NotContains(it, run.Stderr, "NO MATCH")
			}
		})
	})
}
func (*CLIVerificationTestSuite) TestExact(t *gotest.T) {
	t.When("two literal paths are requested and only one runs", func(w *gotest.T) {
		const exact = "--exact=" + cartPath
		w.It("the successful member cannot satisfy the absent member", func(it *gotest.T) {
			parent := verificationRun(it, 2, "--exact=TestCartTestSuite/TestAdd")
			gotest.Contains(it, parent.Stderr, "incomplete exact selection")
			run := verificationRun(it, 2, "-json", exact+"quantity", exact+"p.*")
			gotest.Contains(it, run.Stdout, `"`+cartPath+`quantity":"pass"`)
			gotest.Contains(it, run.Stdout, `"`+cartPath+`p.*":"missing"`)
		})
		w.It("selecting both existing paths records both passes", func(it *gotest.T) {
			run := verificationRun(it, 0, "-json", exact+"quantity", exact+"price")
			gotest.Contains(it, run.Stdout, `"`+cartPath+`price":"pass"`)
			gotest.Contains(it, run.Stdout, `"`+cartPath+`quantity":"pass"`)
			gotest.Contains(it, verificationRun(it, 0, exact+"quantity", exact+"price").Stderr, "tests: 2 passed")
		})
	})
}

func (*CLIVerificationTestSuite) TestRaw(t *gotest.T) {
	t.When("a method delegates a check to a native Go subtest", func(w *gotest.T) {
		w.It("text and JSON verify the same literal path and full-depth pattern", func(it *gotest.T) {
			for _, flag := range []string{"-run=", "--exact="} {
				arg := flag + "TestCartTestSuite/TestRaw/raw"
				gotest.Contains(it, verificationRun(it, 0, arg).Stderr, "tests: 1 passed")
				run := verificationRun(it, 0, "-json", arg)
				_, b := closingResult(it, &run)
				gotest.Equal(it, &tally{Passed: 1}, b)
			}
		})
	})
}
