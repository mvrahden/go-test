package suite_test

import (
	"github.com/mvrahden/go-test/internal/gotestgen/testdata/brokendep/fix"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// BindsBrokenTestSuite compiles by itself; its fixture's package does not.
type BindsBrokenTestSuite struct {
	DB *fix.DbSharedFixture
}

func (s *BindsBrokenTestSuite) TestPasses(t *gotest.T) { gotest.True(t, true) }
