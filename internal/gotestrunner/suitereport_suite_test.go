package gotestrunner_test

import (
	"github.com/mvrahden/go-test/internal/control"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// SuiteReportTestSuite holds how the runner reads what a suite process
// reported on its channel: which functions ran, and what follows from it.
type SuiteReportTestSuite struct{}

func (s *SuiteReportTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

// reported is the done line of the function named name.
func reported(name string, ended control.Ending) control.Line {
	return control.Line{Kind: control.Done, Func: control.FuncID(name), Ended: ended}
}

func (s *SuiteReportTestSuite) TestWhichFunctionsRan(t *gotest.T) {
	const test, fuzz = "TestATestSuite", "FuzzATestSuite_FuzzX"
	entries := []struct {
		Desc   string
		hello  int
		stdout string
		ended  []control.Line
		want   []string
	}{
		{Desc: "a result line", hello: 2, stdout: "PASS\n", want: []string{test, fuzz}},
		{Desc: "a report of the test function alone", hello: 2, stdout: "progress", ended: []control.Line{reported(test, control.EndedOK)}, want: []string{test}},
		{Desc: "a report of both", hello: 2, stdout: "progress", ended: []control.Line{reported(test, control.EndedOK), reported(fuzz, control.EndedOK)}, want: []string{test, fuzz}},
		{Desc: "a report of another function", hello: 2, stdout: "progress", ended: []control.Line{reported("TestBTestSuite", control.EndedOK)}},
		{Desc: "no hello and no result line", stdout: "progress"},
	}
	for sub, row := range gotest.Each(t, entries) {
		got := gotestrunner.ExportRanFunctions(&gotestrunner.SuiteResult{
			Target: gotestrunner.SuiteTarget{SuiteSpec: gotestrunner.SuiteSpec{Package: "example.com/p", SuiteName: test}, FuzzFuncs: []string{fuzz}},
			Stdout: []byte(row.stdout), Hello: row.hello, Ended: row.ended,
		})
		if len(row.want) == 0 {
			gotest.Empty(sub, got)
			continue
		}
		gotest.Equal(sub, row.want, got)
	}
}

func (s *SuiteReportTestSuite) TestAWarningBesideAReport(t *gotest.T) {
	const warning = "testing: warning: no tests to run\n"
	entries := []struct {
		Desc   string
		stderr string
		ended  []control.Line
		want   bool
	}{
		{Desc: "the warning and no report", stderr: warning, want: true},
		{Desc: "the warning beside a report", stderr: warning, ended: []control.Line{reported("TestATestSuite", control.EndedOK)}},
		{Desc: "no warning", stderr: "log\n"},
	}
	for sub, row := range gotest.Each(t, entries) {
		got := gotestrunner.ExportRanNone(&gotestrunner.SuiteResult{Stderr: []byte(row.stderr), Hello: 2, Ended: row.ended})
		gotest.Equal(sub, row.want, got)
	}
}
