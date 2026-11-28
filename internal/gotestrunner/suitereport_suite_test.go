package gotestrunner_test

import (
	"bytes"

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
		{Desc: "hello 1 and no result line", hello: 1, stdout: "progress", want: []string{test, fuzz}},
		{Desc: "a result line ending a longer line", stdout: "progress: 100%PASS\n", want: []string{test, fuzz}},
		{Desc: "a word that only holds PASS", stdout: "PASSED all\n"},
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

func (s *SuiteReportTestSuite) TestAFailureUnderExit0(t *gotest.T) {
	const said = "gotest: TestATestSuite failed and its binary exited 0: a TestMain must exit with m.Run's result\n"
	entries := []struct {
		Desc  string
		mode  gotestrunner.RunMode
		bench bool
		exit  int
		ended control.Ending
		want  int
		says  bool
	}{
		{Desc: "a failed function under exit 0, in a text run", mode: gotestrunner.RunBatchText, ended: control.EndedFailed, want: 1, says: true},
		{Desc: "a failed function under exit 0, in a -json run", mode: gotestrunner.RunCaptureJSON, ended: control.EndedFailed, want: 1, says: true},
		{Desc: "a function that passed, in a text run", mode: gotestrunner.RunBatchText, ended: control.EndedOK},
		{Desc: "a function that passed, in a -json run", mode: gotestrunner.RunCaptureJSON, ended: control.EndedOK},
		{Desc: "a failed function under exit 1, in a text run", mode: gotestrunner.RunBatchText, exit: 1, ended: control.EndedFailed, want: 1},
		{Desc: "a failed function under exit 1, in a -json run", mode: gotestrunner.RunCaptureJSON, exit: 1, ended: control.EndedFailed, want: 1},
		{Desc: "a failed benchmark under exit 0", mode: gotestrunner.RunBatchText, bench: true, ended: control.EndedFailed},
	}
	for sub, row := range gotest.Each(t, entries) {
		var o, e bytes.Buffer
		c := gotestrunner.NewOutputCollector(row.mode, false, gotestrunner.WithWriters(&o, &e))
		c.Register("example.com/p", 1)
		c.RecordResult("example.com/p", 0, gotestrunner.SuiteResult{
			Target:   gotestrunner.SuiteTarget{SuiteSpec: gotestrunner.SuiteSpec{Package: "example.com/p", SuiteName: "TestATestSuite"}, Bench: row.bench},
			Stdout:   []byte("PASS\n"),
			ExitCode: row.exit, Hello: 2, Ended: []control.Line{reported("TestATestSuite", row.ended)},
		})
		gotest.Equal(sub, row.want, c.WorstExitCode())
		if row.says {
			gotest.Contains(sub, e.String(), said)
		} else {
			gotest.NotContains(sub, e.String(), "exited 0")
		}
	}
}

func (s *SuiteReportTestSuite) TestARuntimeThatReportsNothingIsSaidOnce(t *gotest.T) {
	entries := []struct {
		Desc   string
		hellos []int
		bench  bool
		want   string
	}{
		{Desc: "two processes that said hello 1 beside one that said hello 2", hellos: []int{1, 2, 1}, want: "note: 2 suite process(es) ran on a gotest runtime older than v1.42.0, which reports no census of what a text run ran, no test that passes without an assertion, and stops an Each table at its first failing row — update github.com/mvrahden/go-test in go.mod\n"},
		{Desc: "processes that said hello 2 or none", hellos: []int{2, 0}},
		{Desc: "a benchmark's process that said hello 1", hellos: []int{1}, bench: true},
	}
	for sub, row := range gotest.Each(t, entries) {
		var o, e bytes.Buffer
		c := gotestrunner.NewOutputCollector(gotestrunner.RunBatchText, false, gotestrunner.WithWriters(&o, &e))
		c.Register("example.com/p", len(row.hellos))
		for i, hello := range row.hellos {
			c.RecordResult("example.com/p", i, gotestrunner.SuiteResult{
				Target: gotestrunner.SuiteTarget{SuiteSpec: gotestrunner.SuiteSpec{Package: "example.com/p", SuiteName: "TestATestSuite"}, Bench: row.bench},
				Stdout: []byte("PASS\n"), Hello: hello,
			})
		}
		gotestrunner.ExportNoteOldRuntime(c)
		gotest.Equal(sub, row.want, e.String())
	}
}
