package reportguard_test

import (
	"fmt"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// ReportGuardTestSuite is skipped by a guard that prints without a newline.
type ReportGuardTestSuite struct{}

func (s *ReportGuardTestSuite) SuiteGuard() string {
	fmt.Print("checking...")
	return "not here"
}

func (s *ReportGuardTestSuite) TestA(t *gotest.T) { gotest.Equal(t, 1, 1) }
