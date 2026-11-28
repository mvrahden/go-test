package earlyexit_test

import (
	"syscall"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// EarlyExitTestSuite's last test ends the process with status 0 before its
// function does: the binary prints no result and reports no function.
type EarlyExitTestSuite struct{}

func (s *EarlyExitTestSuite) TestFirst(t *gotest.T) { gotest.Equal(t, 1, 1) }

func (s *EarlyExitTestSuite) TestLast(t *gotest.T) {
	gotest.Equal(t, 1, 1)
	syscall.Exit(0)
}
