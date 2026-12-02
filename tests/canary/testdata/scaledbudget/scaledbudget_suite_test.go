package scaledbudget

import "github.com/mvrahden/go-test/pkg/gotest"

// HeldTestSuite reads the fixture.
type HeldTestSuite struct {
	Held *HeldSharedFixture
}

func (s *HeldTestSuite) TestReadsIt(t *gotest.T) { gotest.Equal(t, "up", s.Held.State) }
