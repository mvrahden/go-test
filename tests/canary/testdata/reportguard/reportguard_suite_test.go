package reportguard_test

import (
	"fmt"
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// ReportGuardTestSuite is skipped by a guard that prints without a newline
// and replaces os.Stdout: the binary's result line is printed nowhere.
type ReportGuardTestSuite struct{}

func (s *ReportGuardTestSuite) SuiteGuard() string {
	fmt.Print("checking...")
	if f, err := os.Open(os.DevNull); err == nil {
		os.Stdout = f
	}
	return "not here"
}

func (s *ReportGuardTestSuite) TestA(t *gotest.T) { gotest.Equal(t, 1, 1) }
