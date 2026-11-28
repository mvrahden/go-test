package guard_test

import (
	"fmt"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// GuardPrintsTestSuite is skipped by a guard that prints without a newline.
type GuardPrintsTestSuite struct{}

func (s *GuardPrintsTestSuite) SuiteGuard() string {
	fmt.Print("checking...")
	return "not here"
}

func (s *GuardPrintsTestSuite) TestA(t *gotest.T) { gotest.Equal(t, 1, 1) }
