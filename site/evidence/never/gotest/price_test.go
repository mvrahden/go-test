package price

import "github.com/mvrahden/go-test/pkg/gotest"

type PriceTestSuite struct{}

func (s *PriceTestSuite) TestTotal(t *gotest.T) {
	gotest.Equal(t, 3, 4)
}
