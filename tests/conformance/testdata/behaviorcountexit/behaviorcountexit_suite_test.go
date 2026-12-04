package behaviorcountexit_test

import (
	"syscall"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// ExitAfterTestSuite's method ends the process with status 0 after one of
// its Its failed: the method has no verdict, and the census books it.
type ExitAfterTestSuite struct{}

func (s *ExitAfterTestSuite) TestExits(t *gotest.T) {
	t.It("fails", func(it *gotest.T) { gotest.Fail(it, "deliberate") })
	syscall.Exit(0)
}
