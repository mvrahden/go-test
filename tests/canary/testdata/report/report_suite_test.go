package report_test

import (
	"fmt"
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// ReportTestSuite ends stdout without a newline and replaces os.Stdout: the
// binary's result line is printed nowhere.
type ReportTestSuite struct{}

func (s *ReportTestSuite) TestA(t *gotest.T) {
	fmt.Print("progress: 100%")
	f, err := os.Open(os.DevNull)
	gotest.NoError(t, err)
	os.Stdout = f
	gotest.Equal(t, 1, 1)
}
