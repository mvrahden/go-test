package gotestrunner

import (
	"fmt"
	"slices"

	"github.com/mvrahden/go-test/internal/control"
)

// ranFunctions are the functions gotest generated for r's suite that ran:
// all of them once the binary printed its result line, else each one the
// process reported on its channel.
func ranFunctions(r *SuiteResult) []string {
	names := append([]string{r.Target.SuiteName}, r.Target.FuzzFuncs...)
	if reportsResult(r.Stdout) {
		return names
	}
	var ran []string
	for _, name := range names {
		id := control.FuncID(name)
		if slices.ContainsFunc(r.Ended, func(l control.Line) bool { return l.Func == id }) {
			ran = append(ran, name)
		}
	}
	return ran
}

// ranNone reports whether r's binary warned that it ran no tests and its
// process reported no function: a test that ran may print the warning too.
func ranNone(r *SuiteResult) bool {
	return len(r.Ended) == 0 && warnsNoTests(r.Stderr)
}

// failedUnderExit0 reports whether r's process reported a failed function
// and exited 0, as under a TestMain that drops m.Run's result.
func failedUnderExit0(r *SuiteResult) bool {
	return r.ExitCode == 0 && slices.ContainsFunc(r.Ended, func(l control.Line) bool { return l.Ended == control.EndedFailed })
}

// judgeReport reads what a test run's suite process reported: a failure its
// binary exited 0 over fails the suite, and in a text run the functions that
// ran count for the census. It returns what to say of the suite, "" for
// nothing.
func (c *OutputCollector) judgeReport(pkg string, r *SuiteResult) string {
	var say string
	if failedUnderExit0(r) {
		r.ExitCode = 1
		say = fmt.Sprintf("gotest: %s failed and its binary exited 0: a TestMain must exit with m.Run's result\n", r.Target.SuiteName)
	}
	if c.mode == RunBatchText {
		for _, name := range ranFunctions(r) {
			c.ran = append(c.ran, CensusCase{Pkg: pkg, Path: name})
		}
	}
	return say
}
