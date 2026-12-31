package gotestrunner_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type ReviewBaselineTestSuite struct{}

func (*ReviewBaselineTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

func reviewInputs() (*protocol.Manifest, *protocol.RunResult) {
	clean := false
	m := &protocol.Manifest{Commit: strings.Repeat("a", 40), Dirty: &clean, Version: "v1", GoVersion: "go1.27", BuildContext: strings.Repeat("b", 64), Build: []string{"-ldflags=private"}}
	r := &protocol.RunResult{Packages: protocol.Tally{Passed: 2}, Tests: &protocol.Tally{Passed: 3}, Behaviors: &protocol.Tally{Passed: 3}, Suites: []protocol.SuiteScope{{Package: "z", Test: "TestOne", Status: protocol.ScopeComplete}, {Package: "a", Test: "TestOne", Status: protocol.ScopeComplete}, {Package: "a", Test: "TestTwo", Status: protocol.ScopeComplete}}}
	return m, r
}

func (*ReviewBaselineTestSuite) TestCompatibility(t *gotest.T) {
	m, r := reviewInputs()
	id, why := gotestrunner.ReviewRun(m, r, true)
	gotest.Empty(t, why)
	gotest.Equal(t, []string{"a", "z"}, id.Packages)
	encoded, err := json.Marshal(id)
	gotest.NoError(t, err)
	gotest.NotContains(t, string(encoded), "private")
	*m.Dirty = true
	_, why = gotestrunner.ReviewRun(m, r, true)
	gotest.NotEmpty(t, why)
	head, why := gotestrunner.ReviewRun(m, r, false)
	gotest.Empty(t, why)
	head.Commit = strings.Repeat("c", 40)
	gotest.Empty(t, id.Mismatch(m.Commit, &head))
	gotest.NotEmpty(t, id.Mismatch(head.Commit, &head))
	for _, vary := range []func(*gotestrunner.ReviewIdentity){
		func(x *gotestrunner.ReviewIdentity) { x.Version = "v2" },
		func(x *gotestrunner.ReviewIdentity) { x.GoVersion = "go1.28" },
		func(x *gotestrunner.ReviewIdentity) { x.Flags = "other" },
		func(x *gotestrunner.ReviewIdentity) { x.BuildContext = "other" },
		func(x *gotestrunner.ReviewIdentity) { x.Short = true },
		func(x *gotestrunner.ReviewIdentity) { x.Packages = x.Packages[1:] },
	} {
		other := head
		vary(&other)
		gotest.NotEmpty(t, id.Mismatch(m.Commit, &other))
	}
}

func (*ReviewBaselineTestSuite) TestIneligible(t *gotest.T) {
	for i, vary := range []func(*protocol.Manifest, *protocol.RunResult){
		func(m *protocol.Manifest, _ *protocol.RunResult) { m.Commit = m.Commit[:9] },
		func(m *protocol.Manifest, _ *protocol.RunResult) { m.Dirty = nil },
		func(m *protocol.Manifest, _ *protocol.RunResult) { m.Changed = &protocol.Changed{} },
		func(m *protocol.Manifest, _ *protocol.RunResult) { m.Args = []string{"-count=2"} },
		func(m *protocol.Manifest, _ *protocol.RunResult) { m.Args = []string{"-args", "-custom"} },
		func(m *protocol.Manifest, _ *protocol.RunResult) { m.Build = []string{"-toolexec=external"} },
		func(m *protocol.Manifest, _ *protocol.RunResult) { m.Args = []string{"-run", "TestOne"} },
		func(_ *protocol.Manifest, r *protocol.RunResult) { r.ExitCode = 1 },
		func(_ *protocol.Manifest, r *protocol.RunResult) { r.Suites[1] = r.Suites[0] },
		func(_ *protocol.Manifest, r *protocol.RunResult) { r.Suites[1].Status = protocol.ScopeFiltered },
		func(_ *protocol.Manifest, r *protocol.RunResult) { r.Tests = nil },
	} {
		m, r := reviewInputs()
		vary(m, r)
		_, why := gotestrunner.ReviewRun(m, r, true)
		gotest.NotEmpty(t, why, "variation %d", i)
	}
}

func (*ReviewBaselineTestSuite) TestKeepAndValidate(t *gotest.T) {
	m, r := reviewInputs()
	rec := &protocol.RunRecord{Manifest: *m, Result: *r}
	n := 0
	cases := []gotestrunner.ReviewCase{{Package: "z", Test: "TestOne", Assertions: &n}, {Package: "a", Test: "TestOne"}, {Package: "a", Test: "TestTwo"}}
	data, err := gotestrunner.EncodeReview(rec, cases)
	gotest.NoError(t, err)
	file := filepath.Join(t.TempDir(), "review")
	gotest.NoError(t, gotestrunner.ExportReview(file, rec, data))
	gotest.Error(t, gotestrunner.ExportReview(file, rec, data))
	digest := sha256.Sum256(data)
	rec.ReviewDigest = hex.EncodeToString(digest[:])
	kept := &gotestrunner.KeptRun{ID: "first", Record: *rec}
	local := filepath.Join(filepath.Dir(file), "first.baseline")
	gotest.NoError(t, os.WriteFile(local, data, 0o600))
	_, err = gotestrunner.ReadKeptReview(filepath.Dir(file), kept)
	gotest.NoError(t, err)
	n = 1
	other, err := gotestrunner.EncodeReview(rec, cases)
	gotest.NoError(t, err)
	gotest.NoError(t, os.WriteFile(local, other, 0o600))
	_, err = gotestrunner.ReadKeptReview(filepath.Dir(file), kept)
	gotest.ErrorContains(t, err, "disagree")
	n = 0
	b, err := gotestrunner.ReadReview(file)
	gotest.NoError(t, err)
	if b != nil {
		gotest.Equal(t, cases, b.Cases)
	}
	for _, bad := range []string{"{", strings.Replace(string(data), "TestOne", "TestSix", 1), strings.Repeat("x", 8<<20+1)} {
		gotest.NoError(t, os.WriteFile(file, []byte(bad), 0o600))
		_, err = gotestrunner.ReadReview(file)
		gotest.Error(t, err)
	}
	_, err = gotestrunner.EncodeReview(rec, cases[1:])
	gotest.Error(t, err)
	rec.Imported = true
	_, err = gotestrunner.EncodeReview(rec, cases)
	gotest.Error(t, err)
}

func (*ReviewBaselineTestSuite) TestRetention(t *gotest.T) {
	dir := t.TempDir()
	for _, id := range []string{"0", "1", "2", "3", "4", "5"} {
		path := filepath.Join(dir, id+".baseline")
		gotest.NoError(t, os.WriteFile(path, nil, 0o600))
		gotest.NoError(t, os.Truncate(path, 8<<20))
		if id != "5" {
			gotest.NoError(t, os.WriteFile(filepath.Join(dir, id+".json"), nil, 0o600))
		}
	}
	gotestrunner.ExportPruneReviews(dir)
	paths, err := filepath.Glob(filepath.Join(dir, "*.baseline"))
	gotest.NoError(t, err)
	for i, p := range paths {
		paths[i] = filepath.Base(p)
	}
	gotest.Equal(t, []string{"1.baseline", "2.baseline", "3.baseline", "4.baseline"}, paths)
}

func (*ReviewBaselineTestSuite) TestTextHistory(t *gotest.T) {
	m, r := reviewInputs()
	r.Tests = nil
	r.Behaviors = &protocol.Tally{Passed: 2, Skipped: 1}
	rec := &protocol.RunRecord{Manifest: *m, Result: *r}
	_, why := gotestrunner.RecordedReview(rec, false)
	gotest.Contains(t, why, "summary")

	n := 1
	cases := []gotestrunner.ReviewCase{
		{Package: "z", Test: "TestOne"},
		{Package: "z", Test: "TestOne/TestMethod", Assertions: &n},
		{Package: "a", Test: "TestOne", Assertions: &n},
		{Package: "a", Test: "TestTwo", Skipped: true},
	}
	data, err := gotestrunner.EncodeReview(rec, cases)
	gotest.NoError(t, err)
	digest := sha256.Sum256(data)
	rec.ReviewDigest = hex.EncodeToString(digest[:])
	_, why = gotestrunner.RecordedReview(rec, true)
	gotest.Empty(t, why)
	_, why = gotestrunner.ReviewRun(m, r, true)
	gotest.NotEmpty(t, why, "a stream still needs its own test tally")

	for _, tally := range []protocol.Tally{{Passed: 1, Skipped: 1}, {Passed: 2}} {
		rec.Result.Behaviors = &tally
		_, err = gotestrunner.EncodeReview(rec, cases)
		gotest.Error(t, err)
	}
}

func (*ReviewBaselineTestSuite) TestTextReports(t *gotest.T) {
	const complete = `{"Open":"TestS"}
{"Open":"TestS/TestM"}
{"Open":"TestS/TestP"}
{"Test":"TestS/TestM/a/b","Assertions":2}
{"Test":"TestS/TestP/zero","Assertions":0}
{"Skipped":"TestS/TestM/a/b#01"}
{"Close":"TestS/TestM","Children":2}
{"Close":"TestS/TestP","Children":1}
{"Close":"TestS","Children":2}
`
	t.It("keeps the labels and counts of interleaved methods and distinguishes skips from zero assertions", func(it *gotest.T) {
		rows := gotestrunner.ExportTextReview(complete)
		gotest.Len(it, rows, 6)
		gotest.Zero(it, rows[1].Assertions)
		gotest.Equal(it, &protocol.Stamp{Subtest: "a/b"}, rows[3].Stamp)
		gotest.Equal(it, 2, *rows[3].Assertions)
		gotest.Zero(it, *rows[4].Assertions)
		gotest.True(it, rows[5].Skipped)
		gotest.Zero(it, rows[5].Assertions)
		gotest.Equal(it, &protocol.Stamp{Subtest: "a/b#01", Repeat: 1}, rows[5].Stamp)
	})
	t.It("distinguishes identical paths in the two wrapper instances", func(it *gotest.T) {
		rows := gotestrunner.ExportTextReview(complete + complete)
		gotest.Len(it, rows, 12)
		gotest.Equal(it, rows[3].Test, rows[9].Test)
		gotest.Equal(it, 2, rows[9].Stamp.Instance)
	})
	t.It("discards the whole comparison if any process has an unreliable report", func(it *gotest.T) {
		for _, bad := range []string{
			"", "{\n", `{"Test":"TestS/TestM","Assertions":2}` + "\n",
			strings.TrimSuffix(complete, "\n"),
			strings.Replace(complete, `"Children":2`, `"Children":3`, 1),
			strings.Replace(complete, `"Assertions":2`, `"Failed":true`, 1),
			strings.Replace(complete, `"Assertions":2`, `"Assertions":-1`, 1),
			strings.Replace(complete, `"Open":"TestS/TestM"`, `"Open":"TestQ/TestM"`, 1),
			strings.Replace(complete, `"Open":"TestS/TestM"`, `"Close":"TestS/TestM"`, 1),
			strings.Replace(complete, `"Open":"TestS/TestM"`, `"Open":"TestS/TestM","Test":"TestM"`, 1),
			complete + "{}\n",
			complete + complete + complete,
			complete + strings.ReplaceAll(complete, "TestS", "TestOther"),
			complete + strings.TrimSuffix(complete, `{"Close":"TestS","Children":2}`+"\n"),
		} {
			gotest.Empty(it, gotestrunner.ExportTextReview(complete, bad), "%q", bad)
		}
	})
}
