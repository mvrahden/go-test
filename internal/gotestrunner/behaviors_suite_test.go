package gotestrunner_test

import (
	"fmt"
	"strings"

	"github.com/mvrahden/go-test/internal/control"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// BehaviorsTestSuite holds how a run counts behaviors: the verdicts of the
// tests that had no tests of their own, and of a test that failed while
// none of its own did, from a -json stream and from a text run's reports.
type BehaviorsTestSuite struct{}

func (s *BehaviorsTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

// streamOf is a -json stream of verdicts, each "pkg test action"; a "-"
// test is the package's own verdict.
func streamOf(verdicts ...string) string {
	var b strings.Builder
	for _, v := range verdicts {
		f := strings.Fields(v)
		if f[1] == "-" {
			fmt.Fprintf(&b, `{"Action":%q,"Package":%q}`+"\n", f[2], f[0])
			continue
		}
		fmt.Fprintf(&b, `{"Action":%q,"Package":%q,"Test":%q}`+"\n", f[2], f[0], f[1])
	}
	return b.String()
}

func (s *BehaviorsTestSuite) TestAStreamCountsItsBehaviors(t *gotest.T) {
	const m, w, z = "p TestS/TestM", "p TestS/TestM/when", "p FuzzS_F"
	for sub, row := range gotest.Each(t, []struct {
		Desc     string
		verdicts []string
		want     protocol.Tally
	}{
		{Desc: "a suite whose method's When holds two passing Its", verdicts: []string{w + "/a pass", w + "/b pass", w + " pass", m + " pass", "p TestS pass", "p - pass"}, want: protocol.Tally{Passed: 2}},
		{Desc: "one It of two failing", verdicts: []string{w + "/a pass", w + "/b fail", w + " fail", m + " fail", "p TestS fail"}, want: protocol.Tally{Passed: 1, Failed: 1}},
		{Desc: "a method that fails after its Its passed", verdicts: []string{m + "/a pass", m + "/b pass", m + " fail", "p TestS fail"}, want: protocol.Tally{Passed: 2, Failed: 1}},
		{Desc: "a suite run twice", verdicts: []string{m + "/a pass", m + " pass", "p TestS pass", m + "/a pass", m + " pass", "p TestS pass"}, want: protocol.Tally{Passed: 2}},
		{Desc: "a method run again without its tests", verdicts: []string{m + "/a pass", m + " pass", m + " skip"}, want: protocol.Tally{Passed: 1, Skipped: 1}},
		{Desc: "a method run again that fails alone", verdicts: []string{m + "/a fail", m + " fail", m + "/a pass", m + " fail"}, want: protocol.Tally{Passed: 1, Failed: 2}},
		{Desc: "a subtest whose name holds a slash", verdicts: []string{m + "/a/b pass", m + " pass", "p TestS pass"}, want: protocol.Tally{Passed: 1}},
		{Desc: "a suite skipped with no tests of its own", verdicts: []string{"p TestS skip"}, want: protocol.Tally{Skipped: 1}},
		{Desc: "two packages interleaved", verdicts: []string{m + "/a pass", "q TestS/TestM/a pass", "q TestS/TestM pass", m + " pass"}, want: protocol.Tally{Passed: 2}},
		{Desc: "a parallel pair, child, child, parent", verdicts: []string{m + "/b pass", m + "/a pass", m + " pass"}, want: protocol.Tally{Passed: 2}},
		{Desc: "a package that ended before its method did", verdicts: []string{m + "/a pass", "p - fail", m + " pass"}, want: protocol.Tally{Passed: 2}},
		{Desc: "a fuzz target whose seeds passed", verdicts: []string{z + "/seed#0 pass", z + "/seed#1 pass", z + " pass"}, want: protocol.Tally{Passed: 1}},
		{Desc: "a fuzz target two of whose seeds failed", verdicts: []string{z + "/seed#0 pass", z + "/seed#1 fail", z + "/seed#2 fail", z + " fail"}, want: protocol.Tally{Failed: 1}},
		{Desc: "a fuzz target that failed alone", verdicts: []string{z + "/seed#0 pass", z + " fail"}, want: protocol.Tally{Failed: 1}},
		{Desc: "an It under a fuzz target's seed", verdicts: []string{z + "/seed#0/holds pass", z + "/seed#0/skips skip", z + "/seed#0 pass", z + " pass"}, want: protocol.Tally{Passed: 1}},
		{Desc: "a fuzz target run twice", verdicts: []string{z + "/seed#0 pass", z + " pass", z + "/seed#0 pass", z + " pass"}, want: protocol.Tally{Passed: 2}},
		{Desc: "a test named Fuzz and a lowercase rune", verdicts: []string{"p Fuzzy/a pass", "p Fuzzy/b pass", "p Fuzzy pass"}, want: protocol.Tally{Passed: 2}},
	}) {
		res, _ := gotestrunner.ExportStreamFailures(streamOf(row.verdicts...))
		gotest.NotZero(sub, res)
		gotest.Equal(sub, &row.want, res.Behaviors)
	}
}

// textReport is a text run's suite process of TestS that said hello 3, its
// counts file, its stdout and its done line ending.
func textReport(counts, stdout string, ended control.Ending) gotestrunner.SuiteResult {
	return gotestrunner.SuiteResult{
		Target: gotestrunner.SuiteTarget{SuiteSpec: gotestrunner.SuiteSpec{SuiteName: "TestS"}},
		Counts: []byte(counts), Stdout: []byte(stdout), Hello: 3,
		Ended: []control.Line{{Kind: control.Done, Func: control.FuncID("TestS"), Ended: ended}},
	}
}

// fuzzReport is textReport of a suite process that ran its fuzz target
// FuzzS_F alone.
func fuzzReport(counts, stdout string, ended control.Ending) gotestrunner.SuiteResult {
	r := textReport(counts, stdout, ended)
	r.Target.FuzzFuncs = []string{"FuzzS_F"}
	r.Ended = []control.Line{{Kind: control.Done, Func: control.FuncID("FuzzS_F"), Ended: ended}}
	return r
}

func (s *BehaviorsTestSuite) TestATextRunCountsWhatItsProcessesReport(t *gotest.T) {
	const (
		passing = `{"Test":"TestS/TestM/a","Assertions":1}` + "\n"
		failing = `{"Test":"TestS/TestM/b","Assertions":1,"Failed":true}` + "\n"
		skipped = `{"Test":"","Assertions":0,"Skipped":"TestS/TestM/c"}` + "\n"
		failed  = "--- FAIL: TestS/TestM/b (0.00s)\n--- FAIL: TestS/TestM (0.00s)\n--- FAIL: TestS (0.00s)\n"
	)
	for sub, row := range gotest.Each(t, []struct {
		Desc    string
		results []gotestrunner.SuiteResult
		want    *protocol.Tally
	}{
		{Desc: "leaves that passed, failed and skipped", results: []gotestrunner.SuiteResult{textReport(passing+failing+skipped, failed, control.EndedFailed)}, want: &protocol.Tally{Passed: 1, Failed: 1, Skipped: 1}},
		{Desc: "a method that failed after its leaf passed", results: []gotestrunner.SuiteResult{textReport(passing, "--- FAIL: TestS/TestM (0.00s)\n--- FAIL: TestS (0.00s)\n", control.EndedFailed)}, want: &protocol.Tally{Passed: 1, Failed: 1}},
		{Desc: "a leaf that panicked after it reported", results: []gotestrunner.SuiteResult{textReport(passing, "--- FAIL: TestS/TestM/a (0.00s)\n--- FAIL: TestS/TestM (0.00s)\n--- FAIL: TestS (0.00s)\n", control.EndedFailed)}, want: &protocol.Tally{Failed: 1}},
		{Desc: "a fuzz target two of whose seeds failed", results: []gotestrunner.SuiteResult{fuzzReport("", "--- FAIL: FuzzS_F/seed#1 (0.00s)\n--- FAIL: FuzzS_F/seed#2 (0.00s)\n--- FAIL: FuzzS_F (0.00s)\n", control.EndedFailed)}, want: &protocol.Tally{Failed: 1}},
		{Desc: "a fuzz target whose seeds ran Its", results: []gotestrunner.SuiteResult{fuzzReport(`{"Test":"FuzzS_F/seed#0/holds","Assertions":1}`+"\n"+`{"Test":"","Assertions":0,"Skipped":"FuzzS_F/seed#0/skips"}`+"\n", "", control.EndedOK)}, want: &protocol.Tally{Passed: 1}},
		{Desc: "a suite its guard skipped", results: []gotestrunner.SuiteResult{textReport("", "", control.EndedSkipped)}, want: &protocol.Tally{Skipped: 1}},
		{Desc: "a suite that ran no method", results: []gotestrunner.SuiteResult{textReport("", "", control.EndedOK)}, want: &protocol.Tally{}},
		{Desc: "a suite the runner gave up on beside one a stop kept from starting", results: []gotestrunner.SuiteResult{
			gotestrunner.ExportNeverRan(textReport("", "", 0), "fail"), gotestrunner.ExportNeverRan(textReport("", "", 0), "skip"),
		}, want: &protocol.Tally{Failed: 1, Skipped: 1}},
		{Desc: "a process that said hello 2 beside one that said hello 3", results: []gotestrunner.SuiteResult{textReport(passing, "", control.EndedOK), func() gotestrunner.SuiteResult {
			r := textReport(passing, "", control.EndedOK)
			r.Hello = 2
			return r
		}()}},
		{Desc: "a process that said no hello", results: []gotestrunner.SuiteResult{func() gotestrunner.SuiteResult {
			r := textReport(passing, "", control.EndedOK)
			r.Hello = 0
			return r
		}()}},
	}) {
		var results []gotestrunner.ExportPackageResult
		for i := range row.results {
			results = append(results, gotestrunner.ExportPackageResult{Pkg: "example.com/p", Result: row.results[i]})
		}
		_, _, judged, _ := gotestrunner.ExportTextCensus(results, gotestrunner.DeclaredUnits{}, gotestrunner.PipelineConfig{})
		gotest.NotZero(sub, judged)
		gotest.Equal(sub, row.want, judged.Behaviors)
	}
}

func (s *BehaviorsTestSuite) TestATextRunCountsWhatTheCensusFoundNotRun(t *gotest.T) {
	declared := gotestrunner.DeclaredUnits{Tests: []unit{{Pkg: "example.com/p", Path: "TestS/TestM"}, {Pkg: "example.com/p", Path: "TestS/TestN"}}}
	// The process exited 0 from inside TestN: no done line, no result line.
	r := textReport(`{"Test":"TestS/TestM","Assertions":1}`+"\n", "", control.EndedOK)
	r.Ended = nil
	_, _, judged, _ := gotestrunner.ExportTextCensus([]gotestrunner.ExportPackageResult{{Pkg: "example.com/p", Result: r}}, declared, gotestrunner.PipelineConfig{})

	t.When("the census finds the declared methods without a verdict", func(w *gotest.T) {
		w.It("counts each a failed behavior, as a -json run's stream does", func(it *gotest.T) {
			gotest.NotZero(it, judged)
			gotest.NotZero(it, judged.NotRun)
			gotest.Equal(it, 2, *judged.NotRun)
			gotest.Equal(it, &protocol.Tally{Passed: 1, Failed: 2}, judged.Behaviors)
		})
	})
}

func (s *BehaviorsTestSuite) TestAStreamCountsWhatTheCensusFoundNotRun(t *gotest.T) {
	declared := gotestrunner.DeclaredUnits{Tests: []unit{{Pkg: "p", Path: "TestS/TestM"}}}
	// The process exited inside TestM, after one of its Its failed; the
	// package's verdict comes before the census books TestM.
	res := gotestrunner.ExportStreamCensus(streamOf("p TestS/TestM/a fail", "p - pass"), declared)

	t.When("the census books a method failed one of whose Its failed", func(w *gotest.T) {
		w.It("counts the method a failed behavior beside the It, as it counts it not run", func(it *gotest.T) {
			gotest.NotZero(it, res)
			gotest.NotZero(it, res.NotRun)
			gotest.Equal(it, 1, *res.NotRun)
			gotest.Equal(it, &protocol.Tally{Failed: 2}, res.Behaviors)
		})
	})
}

func (*BehaviorsTestSuite) TestStampedSiblings(t *gotest.T) {
	const starts = `{"Package":"p","Action":"run","Test":"TestS/.","Gotest":{"Subtest":"."}}
{"Package":"p","Action":"run","Test":"TestS/./pkg","Gotest":{"Subtest":"./pkg"}}
`
	for _, order := range [][]string{{".", "./pkg"}, {"./pkg", "."}} {
		stream := starts + streamOf("p TestS/"+order[0]+" pass", "p TestS/"+order[1]+" pass", "p TestS pass", "p - pass")
		live, _ := gotestrunner.ExportStreamFailures(stream)
		rec, err := gotestrunner.RecordOfStream([]byte(stream))
		gotest.NoError(t, err)
		gotest.Equal(t, &protocol.Tally{Passed: 2}, live.Behaviors)
		gotest.Equal(t, live.Behaviors, rec.Result.Behaviors)
	}
}
