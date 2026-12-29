package gotestrunner_test

import (
	"encoding/json"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
	"strings"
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
