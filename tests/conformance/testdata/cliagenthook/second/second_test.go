package second_test

import "github.com/mvrahden/go-test/pkg/gotest"

// SecondTestSuite holds one lint finding: Equal over a true literal.
type SecondTestSuite struct{}

func (s *SecondTestSuite) TestHolds(t *gotest.T) {
	gotest.Equal(t, true, 2 > 1)
}
