package suite_test

import (
	"github.com/mvrahden/go-test/pkg/gotest"
	"github.com/mvrahden/go-test/tests/conformance/testdata/batch/fixbroken/fix"
)

// BindsBrokenTestSuite binds a shared fixture whose package does not compile.
type BindsBrokenTestSuite struct {
	DB *fix.DbSharedFixture
}

func (s *BindsBrokenTestSuite) TestPasses(t *gotest.T) { gotest.True(t, true) }
