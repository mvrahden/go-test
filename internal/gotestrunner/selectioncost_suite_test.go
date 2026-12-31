package gotestrunner_test

import (
	"fmt"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type SelectionCostTestSuite struct{}

// A focused edit in a large workspace. Only one of the 500 wrappers matches.
func (*SelectionCostTestSuite) BenchmarkFilter500(b *gotest.B) {
	p := new(gotestrunner.RunPlan)
	for i := range 500 {
		pkg := fmt.Sprintf("example.org/p%d", i)
		p.Packages = append(p.Packages, gotestrunner.PlannedPackage{Path: pkg, Suites: []gotestrunner.PlannedSuite{{Package: pkg, Name: fmt.Sprintf("Cart%dTestSuite", i), Tests: true}}})
	}
	b.ReportAllocs()
	for b.Loop() {
		names := gotestrunner.ExportTestRun(p, "^TestCart42TestSuite$/^TestAdd$/^valid$", "^TestSlow", nil, nil)
		gotest.Len(b, names, 1)
	}
}
