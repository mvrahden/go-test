package warning_test

import (
	"fmt"
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// WarningTestSuite prints the testing package's own warning from a test
// that ran.
type WarningTestSuite struct{}

func (s *WarningTestSuite) TestA(t *gotest.T) {
	fmt.Fprintln(os.Stderr, "testing: warning: no tests to run")
	gotest.Equal(t, 1, 1)
}
