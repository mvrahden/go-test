package gotestruntime_test

import (
	"github.com/mvrahden/go-test/internal/control"
	"github.com/mvrahden/go-test/pkg/gotest"
	"github.com/mvrahden/go-test/pkg/gotestruntime"
)

// ReportEndTestSuite holds what a generated function's end reads on the
// runner's channel.
type ReportEndTestSuite struct{}

func (s *ReportEndTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

func (s *ReportEndTestSuite) TestWhatAFunctionsEndReads(t *gotest.T) {
	entries := []struct {
		Desc    string
		name    string
		failed  bool
		skipped bool
		want    control.Line
		sends   bool
	}{
		{Desc: "a function that passed", name: "TestFooTestSuite", want: control.Line{Kind: control.Done, Func: control.FuncID("TestFooTestSuite"), Ended: control.EndedOK}, sends: true},
		{Desc: "a function that failed", name: "TestFooTestSuite", failed: true, want: control.Line{Kind: control.Done, Func: control.FuncID("TestFooTestSuite"), Ended: control.EndedFailed}, sends: true},
		{Desc: "a function its guard skipped", name: "TestFooTestSuite", skipped: true, want: control.Line{Kind: control.Done, Func: control.FuncID("TestFooTestSuite"), Ended: control.EndedSkipped}, sends: true},
		{Desc: "a function that failed and was skipped", name: "TestFooTestSuite", failed: true, skipped: true, want: control.Line{Kind: control.Done, Func: control.FuncID("TestFooTestSuite"), Ended: control.EndedFailed}, sends: true},
		{Desc: "a second function of the same name", name: "TestFooTestSuite#01", want: control.Line{Kind: control.Done, Func: control.FuncID("TestFooTestSuite"), Ended: control.EndedOK}, sends: true},
		{Desc: "a fuzz wrapper", name: "FuzzFooTestSuite_FuzzParse", want: control.Line{Kind: control.Done, Func: control.FuncID("FuzzFooTestSuite_FuzzParse"), Ended: control.EndedOK}, sends: true},
		{Desc: "a non-ASCII name", name: "TestÜberTestSuite", want: control.Line{Kind: control.Done, Func: control.FuncID("TestÜberTestSuite"), Ended: control.EndedOK}, sends: true},
		{Desc: "a subtest", name: "TestFooTestSuite/TestA"},
	}
	for sub, row := range gotest.Each(t, entries) {
		line, ok := gotestruntime.ExportEndOf(row.name, row.failed, row.skipped)
		gotest.Equal(sub, row.sends, ok)
		if row.sends {
			gotest.Equal(sub, row.want, line)
		}
	}
}
