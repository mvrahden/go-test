package gotest_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// CountsFileTestSuite holds the file a text run's leaves write their
// assertion counts to, with and without testing's record of subtests.
// Sequential: it swaps the package's reading of that record.
type CountsFileTestSuite struct{}

// BeforeEach creates the file a run would name for the counts.
func (s *CountsFileTestSuite) BeforeEach(t *gotest.T) *string {
	path := filepath.Join(t.TempDir(), "counts")
	gotest.NoError(t, os.WriteFile(path, nil, 0o600))
	return &path
}

// AfterEach has nothing to release: the file lives in the test's temp dir.
func (s *CountsFileTestSuite) AfterEach(t *gotest.T, path *string) {}

func (s *CountsFileTestSuite) TestTestingRecordsSubtests(t *gotest.T, path *string) {
	gotest.True(t, gotest.ExportReadsSubtests(), "testing.T has no hasSub the runtime can read: in a text run a test that only opens raw t.T().Run subtests is counted as a leaf")
}

func (s *CountsFileTestSuite) TestWithoutTheSubtestRecord(t *gotest.T, path *string) {
	t.T().Run("raw", func(*testing.T) {}) //nolint:suite-lifecycle // the raw subtest testing records
	with := gotest.ExportRanSubtests(t.T())
	restore := gotest.ExportWithoutSubtestRecord()
	without := gotest.ExportRanSubtests(t.T())
	opens := gotest.ExportOpensCountsFile(*path)
	restore()

	t.When("testing records the subtest", func(w *gotest.T) {
		w.It("reads the test as no leaf", func(it *gotest.T) {
			gotest.True(it, with)
		})
	})
	t.When("testing has no such record", func(w *gotest.T) {
		w.It("reads the test as a leaf and still opens the counts file", func(it *gotest.T) {
			gotest.False(it, without)
			gotest.True(it, opens)
		})
	})
}
