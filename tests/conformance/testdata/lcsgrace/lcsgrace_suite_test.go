//go:build unix

package lcsgrace

import "github.com/mvrahden/go-test/pkg/gotest"

// FrozenTestSuite never runs a method: the run is stopped during the shared
// fixture's setup.
type FrozenTestSuite struct {
	Frozen *FrozenSharedFixture
}

func (s *FrozenTestSuite) TestNeverRuns(t *gotest.T) {
	mark("running")
}
