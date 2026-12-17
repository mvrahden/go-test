package cart

import "github.com/mvrahden/go-test/pkg/gotest"

type CartTestSuite struct{}

func (s *CartTestSuite) TestSmallOrder(t *gotest.T) {
	gotest.Equal(t, 50.0, Total(50))
}

func (s *CartTestSuite) TestDiscount(t *gotest.T) {
	gotest.Equal(t, 180.0, Total(200))
}
