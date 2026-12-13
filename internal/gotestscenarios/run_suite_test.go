package gotestscenarios_test

import (
	"github.com/mvrahden/go-test/internal/gotestscenarios"
	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ScenariosRunVerdictTestSuite: the exit code of the run --verify made is
// judged beside the scenarios.
type ScenariosRunVerdictTestSuite struct{}

func (s *ScenariosRunVerdictTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

func code(n int) *int { return &n }

func (s *ScenariosRunVerdictTestSuite) TestTheRunsExit(t *gotest.T) {
	for row, r := range gotest.Each(t, []struct {
		Desc              string
		ev                string
		code              *int
		failed            bool
		byDefault, notRun int
		closing           string
	}{
		{Desc: "its own run failed", ev: gotestscenarios.EvidenceRun, code: code(1), failed: true, byDefault: 1,
			closing: "gotest scenarios: FAIL exit 1 | scenarios: 0 | evidence: run, exited 1 | fail-on: ambiguous,failing"},
		{Desc: "its own run was stopped", ev: gotestscenarios.EvidenceRun, code: code(130), failed: true, byDefault: 1,
			closing: "gotest scenarios: FAIL exit 1 | scenarios: 0 | evidence: run, exited 130 | fail-on: ambiguous,failing"},
		{Desc: "its own run passed", ev: gotestscenarios.EvidenceRun, code: code(0),
			closing: "gotest scenarios: PASS exit 0 | scenarios: 0 | evidence: run | fail-on: ambiguous,failing"},
		{Desc: "a saved stream of a failed run", ev: gotestscenarios.EvidenceInput, code: code(1),
			closing: "gotest scenarios: PASS exit 0 | scenarios: 0 | evidence: input | fail-on: ambiguous,failing"},
		{Desc: "a stream the run did not close", ev: gotestscenarios.EvidenceRun,
			closing: "gotest scenarios: PASS exit 0 | scenarios: 0 | evidence: run | fail-on: ambiguous,failing"},
	}) {
		doc := gotestscenarios.Bind(nil, nil, &gotestscenarios.Options{Evidence: r.ev, Run: &gotestspec.RunInfo{ExitCode: r.code}})
		gotest.NotZero(row, doc.Run)
		gotest.Equal(row, r.failed, doc.Run.Failed)
		gotest.Equal(row, r.byDefault, gotestscenarios.ExitCode(&doc, gotestscenarios.DefaultFailOn))
		gotest.Equal(row, r.notRun, gotestscenarios.ExitCode(&doc, []string{gotestscenarios.StatusNotRun}))
		gotest.Equal(row, r.closing, gotestscenarios.ClosingLine(&doc, gotestscenarios.Verdict{ExitCode: r.byDefault, FailOn: gotestscenarios.DefaultFailOn}))
	}
}

// ScenariosFreshnessTestSuite: a scenario whose package changed since the
// run is stale, and its clauses keep the run's verdict.
type ScenariosFreshnessTestSuite struct{}

func (s *ScenariosFreshnessTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

// passedTree is one package whose When holds one It that passed with an
// assertion.
func passedTree(fresh gotestspec.Freshness) []*gotestspec.Package {
	leaf := &gotestspec.Node{Name: "charges", SourceLabel: "charges the card", Vocab: gotestspec.VocabIt, File: "a_test.go", Line: 9, Status: gotestspec.StatusPass, Assertions: code(1)}
	when := &gotestspec.Node{Name: "placed", SourceLabel: "the order is placed", Vocab: gotestspec.VocabWhen, File: "a_test.go", Line: 8, Status: gotestspec.StatusPass, Children: []*gotestspec.Node{leaf}}
	method := &gotestspec.Node{Name: "TestPlacing", File: "a_test.go", Line: 7, Status: gotestspec.StatusPass, Children: []*gotestspec.Node{when}}
	suite := &gotestspec.Node{Name: "OrdersTestSuite", Status: gotestspec.StatusPass, Children: []*gotestspec.Node{method}}
	return []*gotestspec.Package{{Path: "mod/orders", InputHash: "h", Freshness: fresh, Nodes: []*gotestspec.Node{suite}}}
}

func (s *ScenariosFreshnessTestSuite) TestAPackageChangedSinceTheRun(t *gotest.T) {
	spec := gotestscenarios.Parse("orders", "specs/orders/spec.md", []byte("## Requirements\n\n### Requirement: Placing\nIt SHALL charge.\n\n#### Scenario: Placed\n- **WHEN** the order is placed\n- **THEN** charges the card\n"))
	for row, r := range gotest.Each(t, []struct {
		Desc             string
		fresh            gotestspec.Freshness
		evidence         string
		scenario, clause string
	}{
		{Desc: "stale", fresh: gotestspec.FreshStale, evidence: gotestscenarios.EvidenceInput, scenario: gotestscenarios.StatusStale, clause: gotestscenarios.StatusVerified},
		{Desc: "current", fresh: gotestspec.FreshCurrent, evidence: gotestscenarios.EvidenceInput, scenario: gotestscenarios.StatusVerified, clause: gotestscenarios.StatusVerified},
		{Desc: "unknown", fresh: gotestspec.FreshUnknown, evidence: gotestscenarios.EvidenceInput, scenario: gotestscenarios.StatusVerified, clause: gotestscenarios.StatusVerified},
		{Desc: "not judged", evidence: gotestscenarios.EvidenceInput, scenario: gotestscenarios.StatusVerified, clause: gotestscenarios.StatusVerified},
		{Desc: "stale without evidence", fresh: gotestspec.FreshStale, evidence: gotestscenarios.EvidenceNone, scenario: gotestscenarios.StatusBound, clause: gotestscenarios.StatusBound},
	}) {
		doc := gotestscenarios.Bind([]gotestscenarios.Spec{spec}, passedTree(r.fresh), &gotestscenarios.Options{Evidence: r.evidence})
		gotest.Len(row, doc.Scenarios, 1)
		gotest.Equal(row, r.scenario, doc.Scenarios[0].Status)
		gotest.Len(row, doc.Scenarios[0].Clauses, 1)
		gotest.Equal(row, r.clause, doc.Scenarios[0].Clauses[0].Status)
	}
}

func (s *ScenariosFreshnessTestSuite) TestStaleInThePolicy(t *gotest.T) {
	t.When("stale is named without --check-fresh", func(w *gotest.T) {
		w.It("is refused, naming --check-fresh", func(it *gotest.T) {
			_, err := gotestscenarios.ParseClasses("stale", true, false)
			gotest.ErrorContains(it, err, "stale needs --check-fresh")
		})
	})
	t.When("all is named", func(w *gotest.T) {
		w.It("holds stale only with --check-fresh", func(it *gotest.T) {
			fresh, err := gotestscenarios.ParseClasses("all", true, true)
			gotest.NoError(it, err)
			gotest.Contains(it, fresh, gotestscenarios.StatusStale)
			plain, err := gotestscenarios.ParseClasses("all", true, false)
			gotest.NoError(it, err)
			gotest.NotContains(it, plain, gotestscenarios.StatusStale)
		})
	})
}
