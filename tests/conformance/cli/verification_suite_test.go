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
	return selectionProbe(t, "verification", exit, args...)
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

func selectionProbe(t *gotest.T, pkg string, exit int, args ...string) testkit.Run {
	run, err := testkit.RunCLIWithEnv(t.Context(), ".", []string{"GOTEST_CI=0", "GOTEST_AGENT=0"}, append(args, "../testdata/"+pkg+"/")...)
	gotest.NoError(t, err)
	gotest.Equal(t, exit, run.Exit, "args %v: %s %s", args, run.Stdout, run.Stderr)
	return run
}

func (*CLIVerificationTestSuite) TestFuzzSelection(t *gotest.T) {
	t.When("a positive pattern enters a fuzz target to select an input", func(w *gotest.T) {
		w.It("a missing input earns no pass and a matching input earns one target verdict", func(it *gotest.T) {
			const pkg = "behaviorcountfuzz"
			const target = "-run=FuzzFuzzCountTestSuite_FuzzPasses/"
			missed := selectionProbe(it, pkg, 2, "-json", "-run=FuzzCountTestSuite/TYPO")
			_, b := closingResult(it, &missed)
			gotest.Equal(it, &tally{}, b)
			gotest.Equal(it, 2, replayStream(it, missed.Stdout, "spec").Exit)
			selectionProbe(it, pkg, 2, target+"missing")
			hit := selectionProbe(it, pkg, 0, "-json", target+"seed#0")
			_, b = closingResult(it, &hit)
			gotest.Equal(it, &tally{Passed: 1}, b)
			selectionProbe(it, pkg, 1, "-run=FuzzFuzzCountTestSuite_FuzzTwoFail/seed#1")
		})
	})
}

func (*CLIVerificationTestSuite) TestExclusions(t *gotest.T) {
	t.When("a positive pattern misses beside an excluded suite or an unrelated skip pattern", func(w *gotest.T) {
		w.It("unrelated exclusions cannot satisfy the request in any view", func(it *gotest.T) {
			const pattern = "-run=RunsTestSuite/Typo"
			for _, mode := range []string{"-json", "--agent", "spec", "summary"} {
				selectionProbe(it, "clinotests", 2, mode, pattern)
			}
			selectionProbe(it, "clinotests", 2, pattern)
			verificationRun(it, 2, "-run=Cart/TYPO", "-skip=Nothing")
			selectionProbe(it, "clinotests", 0, "-json", "-run=GuardedTestSuite/TestNever")
		})
	})
	t.When("a native child is selected alongside a skip filter", func(w *gotest.T) {
		w.It("text and JSON count the same surviving native child", func(it *gotest.T) {
			const pattern = "-run=Cart/TestRaw/raw"
			const skip = "-skip=Cart/TestRaw/other"
			gotest.Contains(it, verificationRun(it, 0, "-run=Cart/TestRaw", skip).Stderr, "tests: 1 passed")
			gotest.Contains(it, verificationRun(it, 0, pattern, skip).Stderr, "tests: 1 passed")
			run := verificationRun(it, 0, "-json", pattern, skip)
			_, b := closingResult(it, &run)
			gotest.Equal(it, &tally{Passed: 1}, b)
		})
	})
}

func (*CLIVerificationTestSuite) TestDescendants(t *gotest.T) {
	t.When("a request names a missing child and the skip names a sibling", func(w *gotest.T) {
		w.It("the sibling cannot excuse the miss and a matching exclusion still permits emptiness", func(it *gotest.T) {
			const skip = "-skip=Cart/TestAdd/one_item/^price$"
			run := verificationRun(it, 2, "-json", "--live", "-run=Cart/TestAdd/one_item/^missing$", skip)
			gotest.Contains(it, run.Stdout, `"Status":"no-match"`)
			gotest.Equal(it, 2, replayStream(it, run.Stdout, "summary").Exit)
			verificationRun(it, 0, "-run=Cart/TestAdd/one_item/^price$", skip)
			verificationRun(it, 2, "-run=Cart/TestRaw/^missing$", "-skip=Cart/TestRaw/^other$")
			const fuzz = "FuzzFuzzCountTestSuite_FuzzPasses/"
			selectionProbe(it, "behaviorcountfuzz", 2, "-run="+fuzz+"missing", "-skip="+fuzz+"other")
		})
	})
	t.When("a positive pattern explicitly excludes a method of the external twin", func(w *gotest.T) {
		w.It("the external method and a duplicate with a Go suffix permit an empty selection", func(it *gotest.T) {
			run := verificationRun(it, 0, "-json", "-run=Cart/TestRemove", "-skip=Cart/TestRemove")
			gotest.Contains(it, run.Stdout, `"Status":"empty"`)
			verificationRun(it, 0, "-run=Cart/TestRemove", "-skip=.")
			const duplicate = "^TestTwinTestSuite$/^TestShared#01$"
			selectionProbe(it, "specslashes", 0, "-run="+duplicate, "-skip="+duplicate)
			verificationRun(it, 2, "-run=Cart/TestAbsent", "-skip=Cart/TestRemove")
		})
	})
}

func (*CLIVerificationTestSuite) TestSynthetic(t *gotest.T) {
	t.When("a missing fuzz input leaves a synthetic suite empty", func(w *gotest.T) {
		w.It("live and replayed views count only real matches even beside a passing alternative", func(it *gotest.T) {
			const miss = "-run=FuzzFuzzCountTestSuite_FuzzPasses/missing"
			const pkg = "behaviorcountfuzz"
			const mixed = miss + "|Cart/TestRemove"
			const cart = "../testdata/verification/"
			empty := selectionProbe(it, pkg, 2, "-json", miss)
			one := selectionProbe(it, pkg, 0, "-json", mixed, cart)
			_, counts := closingResult(it, &one)
			gotest.Equal(it, &tally{Passed: 1}, counts)
			for _, cmd := range []string{"spec", "summary"} {
				gotest.NotContains(it, selectionProbe(it, pkg, 2, cmd, miss).Stdout, "1 passed")
				gotest.NotContains(it, replayStream(it, empty.Stdout, cmd).Stdout, "1 passed")
				want := "1 test passed"
				if cmd == "spec" {
					want = "1 behavior: 1 passed"
				}
				gotest.Contains(it, selectionProbe(it, pkg, 0, cmd, mixed, cart).Stdout, want)
				gotest.Contains(it, replayStream(it, one.Stdout, cmd).Stdout, want)
			}
		})
	})
}

func (*CLIVerificationTestSuite) TestLiteralBoundaries(t *gotest.T) {
	t.When("parallel siblings are named . and ./pkg", func(w *gotest.T) {
		const path = "TestParallelSlashesTestSuite/TestPatterns/a_package_pattern_is_read/."
		const exact = "--exact=" + path
		w.It("selecting the shorter leaf alone never starts the longer sibling", func(it *gotest.T) {
			run := selectionProbe(it, "specslashes", 0, "-json", exact)
			gotest.NotContains(it, run.Stdout, `"Test":"`+path+`/pkg"`)
			_, b := closingResult(it, &run)
			gotest.Equal(it, &tally{Passed: 1}, b)
			gotest.Contains(it, replayStream(it, run.Stdout, "summary").Stdout, "1 test passed")
			gotest.Contains(it, selectionProbe(it, "specslashes", 0, "--agent", exact).Stdout, "tests: 1 passed")
		})
		w.It("selecting both credits each independently of completion order", func(it *gotest.T) {
			run := selectionProbe(it, "specslashes", 0, "-json", "--live", exact, exact+"/pkg")
			_, b := closingResult(it, &run)
			gotest.Equal(it, &tally{Passed: 2}, b)
			gotest.Contains(it, run.Stdout, `"`+path+`":"pass"`)
			gotest.Contains(it, run.Stdout, `"`+path+`/pkg":"pass"`)
			gotest.Contains(it, selectionProbe(it, "specslashes", 0, exact, exact+"/pkg").Stderr, "tests: 2 passed")
		})
	})
	t.When("a CI selector reaches only the parent of a missing native child", func(w *gotest.T) {
		w.It("traversal earns no vacuous pass and every view reports the unmet selection", func(it *gotest.T) {
			for _, flag := range []string{"-run=", "--exact="} {
				arg := flag + "TestCartTestSuite/TestRaw/missing"
				for _, mode := range []string{"-json", "--agent", "spec", "summary"} {
					run := verificationRun(it, 2, mode, "--ci", arg)
					gotest.NotContains(it, run.Stderr, "passed without an assertion")
					if mode == "-json" {
						gotest.Equal(it, 2, replayStream(it, run.Stdout, "summary").Exit)
					}
				}
				verificationRun(it, 2, "--ci", arg)
			}
			verificationRun(it, 0, "--ci", "-json", "--exact=TestCartTestSuite/TestRaw/raw")
			verificationRun(it, 2, "--ci", "-json", "--exact=TestCartTestSuite/TestRaw")
			selectionProbe(it, "specslashes", 2, "--ci", "-json", "-run=Slashes/TestRepeats/a_module_is_listed_twice/seed#01/missing")
		})
	})
}

func (*CLIVerificationTestSuite) TestExactEvidence(t *gotest.T) {
	const base = "--exact=TestPathsTestSuite/"
	t.When("a longer literal path shares a prefix with an It or a row", func(w *gotest.T) {
		w.It("only the requested callback runs even if the shorter sibling would fail", func(it *gotest.T) {
			for _, method := range []string{"TestOutcomes", "TestRows"} {
				arg := base + method + "/a/b"
				run := selectionProbe(it, "exactpaths", 0, "--ci", "-json", arg)
				_, b := closingResult(it, &run)
				gotest.Equal(it, &tally{Passed: 1}, b)
				gotest.Contains(it, selectionProbe(it, "exactpaths", 0, arg).Stderr, "tests: 1 passed")
				selectionProbe(it, "exactpaths", 1, base+method+"/a")
			}
		})
	})
	t.When("a native parent runs another native subtest", func(w *gotest.T) {
		w.It("an exact parent request cannot claim the inner pass and an observed leaf can pass", func(it *gotest.T) {
			const native = base + "TestNative/"
			for _, name := range []string{"outer", "opaque", "asserting"} {
				run := selectionProbe(it, "exactpaths", 2, "--ci", "-json", "--live", native+name)
				_, b := closingResult(it, &run)
				gotest.Equal(it, &tally{}, b)
				gotest.Contains(it, run.Stdout, `"Status":"incomplete"`)
				if name == "outer" {
					gotest.Contains(it, run.Stdout, `"TestPathsTestSuite/TestNative/outer":"unverified"`)
					gotest.Equal(it, 2, replayStream(it, run.Stdout, "summary").Exit)
				}
			}
			selectionProbe(it, "exactpaths", 2, "--ci", native+"outer")
			selectionProbe(it, "exactpaths", 0, "--ci", native+"outer/inner")
			selectionProbe(it, "exactpaths", 0, "--ci", "-json", native+"asserting/inner")
		})
	})
}
