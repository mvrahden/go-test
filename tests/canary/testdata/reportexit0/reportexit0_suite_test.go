package reportexit0_test

import (
	"os"
	"testing"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// TestMain exits 0 whatever m.Run returned: the binary's exit code hides a
// failed test.
func TestMain(m *testing.M) {
	m.Run()
	os.Exit(0)
}

// ReportExit0TestSuite fails one of its two tests.
type ReportExit0TestSuite struct{}

func (s *ReportExit0TestSuite) TestBroken(t *gotest.T) { gotest.Equal(t, 1, 2) }

func (s *ReportExit0TestSuite) TestFine(t *gotest.T) { gotest.Equal(t, 1, 1) }
