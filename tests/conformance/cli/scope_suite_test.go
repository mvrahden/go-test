package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type CLISuiteEvidenceTestSuite struct{}

func (s *CLISuiteEvidenceTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 2 * time.Minute}
}

func evidenceFile(t *gotest.T, stream string) string {
	path := filepath.Join(t.TempDir(), "evidence.jsonl")
	gotest.NoError(t, os.WriteFile(path, []byte(stream), 0o600))
	return path
}

func (s *CLISuiteEvidenceTestSuite) TestFilteredEvidence(t *gotest.T) {
	tr := freshTree{dir: ".", cache: t.TempDir()}
	filter := "^TestNotRunTestSuite$/^TestRowsAfterAFailure$/^first$"
	run := tr.run(t, "-json", "../testdata/specnotrun/", "-run="+filter)
	gotest.Equal(t, 0, run.Exit, "stderr: %s", run.Stderr)
	path := evidenceFile(t, run.Stdout)
	list := tr.run(t, "runs", "--format=json")
	spec := tr.run(t, "spec", "--input="+path, "--format=json")
	summary := tr.run(t, "summary", "--input="+path, "--no-color")

	t.When("a passing suite run selects a single table row with -run", func(w *gotest.T) {
		w.It("the stream, record listing, spec and summary identify the suite as filtered and the stream holds only the selected row's verdict", func(it *gotest.T) {
			gotest.Equal(it, "pass", run.Verdict("TestNotRunTestSuite/TestRowsAfterAFailure/first"))
			gotest.Empty(it, run.Verdict("TestNotRunTestSuite/TestRowsAfterAFailure/second"))
			gotest.Empty(it, run.Verdict("TestNotRunTestSuite/TestRowsAfterAFailure/third"))
			rec, err := gotestrunner.RecordOfStream([]byte(run.Stdout))
			gotest.NoError(it, err)
			gotest.Len(it, rec.Result.Suites, 1)
			gotest.Equal(it, protocol.ScopeFiltered, rec.Result.Suites[0].Status)
			gotest.Contains(it, rec.Result.Suites[0].Reason, "-run "+filter)
			gotest.Equal(it, 0, list.Exit, list.Stderr)
			gotest.Contains(it, list.Stdout, `"suites":[{"package":`)
			gotest.Contains(it, list.Stdout, `"test":"TestNotRunTestSuite","status":"filtered"`)
			gotest.Equal(it, 0, spec.Exit, spec.Stderr)
			gotest.Contains(it, spec.Stdout, `"test":"TestNotRunTestSuite","status":"filtered"`)
			gotest.Equal(it, 0, summary.Exit, summary.Stderr)
			gotest.Contains(it, summary.Stdout, "Suite scope filtered")
			gotest.Contains(it, summary.Stdout, "-run "+filter)
		})
	})
}

func (s *CLISuiteEvidenceTestSuite) TestGuardedEvidence(t *gotest.T) {
	tr := freshTree{dir: ".", cache: t.TempDir()}
	run := tr.run(t, "-json", "../testdata/declaredguard/")
	text := tr.run(t, "../testdata/declaredguard/")
	list := tr.run(t, "runs", "--format=json")
	t.When("a test suite's guard returns a reason", func(w *gotest.T) {
		w.It("the suite's passing package verdict does not make the suite complete and the scope gives its guard reason", func(it *gotest.T) {
			gotest.Equal(it, 0, run.Exit, run.Stderr)
			gotest.Equal(it, 0, text.Exit, text.Stderr)
			rec, err := gotestrunner.RecordOfStream([]byte(run.Stdout))
			gotest.NoError(it, err)
			gotest.Equal(it, 1, rec.Result.Packages.Passed)
			gotest.Len(it, rec.Result.Suites, 1)
			gotest.Equal(it, protocol.ScopeGuarded, rec.Result.Suites[0].Status)
			gotest.Equal(it, "the guard keeps this suite from running", rec.Result.Suites[0].Reason)
			gotest.Equal(it, 0, list.Exit, list.Stderr)
			gotest.Equal(it, 2, strings.Count(list.Stdout, `"test":"TestGuardedTestSuite","status":"guarded","reason":"the guard keeps this suite from running"`))
		})
	})
}

func (s *CLISuiteEvidenceTestSuite) TestOldEvidence(t *gotest.T) {
	// A manifest and close can be present without recording suite scope.
	const old = `{"Action":"start","Package":"gotest run","RunLevel":true,"Manifest":{"Version":"v1.43.0","Args":["-json"]}}
{"Action":"run","Package":"example.com/older","Test":"TestOldTestSuite"}
{"Action":"pass","Package":"example.com/older","Test":"TestOldTestSuite"}
{"Action":"pass","Package":"example.com/older"}
{"Action":"pass","Package":"gotest run","RunLevel":true,"Result":{"ExitCode":0,"Packages":{"Passed":1}}}
`
	path := evidenceFile(t, old)
	tr := freshTree{dir: ".", cache: t.TempDir()}
	t.When("spec and summary render a passing stream whose run holds no suite scopes", func(w *gotest.T) {
		w.It("they show unknown suite scope", func(it *gotest.T) {
			for _, name := range []string{"spec", "summary"} {
				replay := tr.run(it, name, "--input="+path, "--format=json")
				gotest.Equal(it, 0, replay.Exit, replay.Stderr)
				gotest.Contains(it, replay.Stdout, `"package":"example.com/older","test":"TestOldTestSuite","status":"unknown"`)
			}
		})
	})
}

func (s *CLISuiteEvidenceTestSuite) TestDeadlineEvidence(t *gotest.T) {
	tr := freshTree{dir: ".", cache: t.TempDir()}
	t.When("the run deadline stops a running suite", func(w *gotest.T) {
		w.It("the saved suite scope is interrupted with the deadline as its cause", func(it *gotest.T) {
			pkg := "../testdata/clitimeoutctx/"
			warm := tr.runEnv(it, []string{"CLITIMEOUT_WARM=1"}, pkg)
			gotest.Equal(it, 0, warm.Exit, warm.Stderr)
			run := tr.run(it, "-json", "--timeout="+testkit.Scaled(10*time.Second).String(), pkg)
			gotest.Equal(it, 1, run.Exit, run.Stderr)
			gotest.Contains(it, run.Stderr, "while running:")
			rec, err := gotestrunner.RecordOfStream([]byte(run.Stdout))
			gotest.NoError(it, err)
			gotest.Len(it, rec.Result.Suites, 1)
			gotest.Equal(it, protocol.ScopeInterrupted, rec.Result.Suites[0].Status)
			gotest.Equal(it, "run deadline expired", rec.Result.Suites[0].Reason)
			list := tr.run(it, "runs", "--format=json")
			gotest.Contains(it, list.Stdout, `"status":"interrupted","reason":"run deadline expired"`)
		})
	})
}

type inspectedEvidence struct {
	Packages []struct {
		Freshness string
		Reuse     *gotestspec.LocalReuse
	}
	Runs []struct {
		Packages struct{ Current int }
		Ran      []struct{ Reuse *gotestspec.LocalReuse }
	}
}

func inspectEvidence(t *gotest.T, run *testkit.Run) inspectedEvidence {
	gotest.Equal(t, 0, run.Exit, run.Stderr)
	var report inspectedEvidence
	gotest.NoError(t, json.Unmarshal([]byte(run.Stdout), &report))
	return report
}

func (s *CLISuiteEvidenceTestSuite) TestLocalReuse(t *gotest.T) {
	tr := stageInputs(t)
	good, bad := []string{"INPUTS_PROBE=a private value"}, []string{"INPUTS_PROBE=bad"}
	run := tr.runEnv(t, good, "-json", "-tags=probe", "./envread/")
	gotest.Equal(t, 0, run.Exit, run.Stderr)
	path := evidenceFile(t, run.Stdout)
	check := func(t *gotest.T, tr freshTree, env []string, name string) inspectedEvidence {
		run := tr.runEnv(t, env, name, "--check-fresh", "--format=json", "--input="+path)
		return inspectEvidence(t, &run)
	}

	t.When("a saved passing stream and its local record are inspected before and after changing only an observed environment variable", func(w *gotest.T) {
		w.It("source freshness still matches but all three views recommend rerunning the package because its inputs changed, as --changed does", func(it *gotest.T) {
			before := check(it, tr, good, "spec")
			gotest.Len(it, before.Packages, 1)
			gotest.NotZero(it, before.Packages[0].Reuse)
			gotest.Equal(it, "reusable", before.Packages[0].Reuse.Status)
			for _, name := range []string{"spec", "summary"} {
				after := check(it, tr, bad, name)
				gotest.Len(it, after.Packages, 1)
				gotest.Equal(it, "current", after.Packages[0].Freshness)
				gotest.NotZero(it, after.Packages[0].Reuse)
				assertProbeRerun(it, after.Packages[0].Reuse)
			}
			listRun := tr.runEnv(it, bad, "runs", "--format=json")
			list := inspectEvidence(it, &listRun)
			gotest.Len(it, list.Runs, 1)
			gotest.Equal(it, 1, list.Runs[0].Packages.Current)
			gotest.Len(it, list.Runs[0].Ran, 1)
			gotest.NotZero(it, list.Runs[0].Ran[0].Reuse)
			assertProbeRerun(it, list.Runs[0].Ran[0].Reuse)
			incremental := tr.runEnv(it, bad, "--changed", "-tags=probe", "./envread/")
			gotest.Equal(it, 1, incremental.Exit, incremental.Stderr)
			gotest.Contains(it, incremental.Stderr, readChanged+"$INPUTS_PROBE")
			gotest.NotContains(it, run.Stdout, "INPUTS_PROBE")
			gotest.NotContains(it, run.Stdout, "a private value")
		})
		w.It("a copy inspected without the local record has unavailable local reuse", func(it *gotest.T) {
			remote := freshTree{dir: tr.dir, cache: it.TempDir()}
			doc := check(it, remote, good, "summary")
			gotest.Len(it, doc.Packages, 1)
			gotest.Equal(it, "current", doc.Packages[0].Freshness)
			gotest.NotZero(it, doc.Packages[0].Reuse)
			gotest.Equal(it, "unavailable", doc.Packages[0].Reuse.Status)
			gotest.Contains(it, doc.Packages[0].Reuse.Reason, "no matching local run record")
			gotest.Equal(it, 0, remote.run(it, "runs", "--import="+path).Exit)
			importRun := remote.run(it, "runs", "--format=json")
			imported := inspectEvidence(it, &importRun)
			gotest.Len(it, imported.Runs, 1)
			gotest.Len(it, imported.Runs[0].Ran, 1)
			gotest.NotZero(it, imported.Runs[0].Ran[0].Reuse)
			gotest.Equal(it, "unavailable", imported.Runs[0].Ran[0].Reuse.Status)
		})
	})
}

func assertProbeRerun(t *gotest.T, reuse *gotestspec.LocalReuse) {
	gotest.Equal(t, "rerun", reuse.Status)
	gotest.Contains(t, reuse.Reason, "observed inputs changed")
	gotest.Contains(t, reuse.Reason, "$INPUTS_PROBE")
	gotest.Regexp(t, `gotest -tags=probe inputs/envread$`, reuse.Rerun)
}
