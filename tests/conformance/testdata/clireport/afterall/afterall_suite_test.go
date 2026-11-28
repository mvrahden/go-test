package afterall_test

import (
	"fmt"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// AfterAllPrintsTestSuite prints last in AfterAll, without a newline.
type AfterAllPrintsTestSuite struct{}

func (s *AfterAllPrintsTestSuite) BeforeAll(t *gotest.T) {}

func (s *AfterAllPrintsTestSuite) AfterAll(t *gotest.T) { fmt.Print("closing db...") }

func (s *AfterAllPrintsTestSuite) TestA(t *gotest.T) { gotest.Equal(t, 1, 1) }
