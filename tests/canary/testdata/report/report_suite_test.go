package report_test

import (
	"fmt"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// ReportTestSuite ends stdout without a newline: the binary's result line
// follows on the same line.
type ReportTestSuite struct{}

func (s *ReportTestSuite) TestA(t *gotest.T) {
	fmt.Print("progress: 100%")
	gotest.Equal(t, 1, 1)
}
