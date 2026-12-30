package gotestrunner_test

import (
	"fmt"
	"path/filepath"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ReviewCostTestSuite measures the additional work after event indexing.
// Use a fixed case count so revisions can be compared on the same host.
type ReviewCostTestSuite struct{}

func reviewWorkload() (*protocol.RunRecord, []gotestrunner.ReviewCase) {
	m, r := reviewInputs()
	const pkg = "example.org/project/orders"
	const wrapper = "TestOrderTestSuite"
	r.Suites = []protocol.SuiteScope{{Package: pkg, Test: wrapper, Status: protocol.ScopeComplete}}
	r.Packages.Passed = 1
	cases := []gotestrunner.ReviewCase{{Package: pkg, Test: wrapper, Stamp: &protocol.Stamp{Subtest: wrapper}}}
	count := 3
	for i := range 1000 {
		name := fmt.Sprintf("TestOrder%04d", i)
		cases = append(cases, gotestrunner.ReviewCase{Package: pkg, Test: wrapper + "/" + name, Stamp: &protocol.Stamp{Subtest: name}, Assertions: &count})
	}
	r.Tests.Passed = len(cases)
	r.Behaviors.Passed = len(cases) - 1
	return &protocol.RunRecord{Manifest: *m, Result: *r}, cases
}

func (*ReviewCostTestSuite) BenchmarkEncode1000(b *gotest.B) {
	rec, cases := reviewWorkload()
	var data []byte
	var err error
	b.ReportAllocs()
	for b.Loop() {
		data, err = gotestrunner.EncodeReview(rec, cases)
	}
	gotest.NoError(b, err)
	b.ReportMetric(float64(len(data)), "bytes/file")
}

func (*ReviewCostTestSuite) BenchmarkRead1000(b *gotest.B) {
	rec, cases := reviewWorkload()
	data, err := gotestrunner.EncodeReview(rec, cases)
	gotest.NoError(b, err)
	file := filepath.Join(b.TempDir(), "review.baseline")
	gotest.NoError(b, gotestrunner.ExportReview(file, rec, data))
	b.ReportAllocs()
	for b.Loop() {
		_, err = gotestrunner.ReadReview(file)
	}
	gotest.NoError(b, err)
}
