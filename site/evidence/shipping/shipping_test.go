package shipping

import "github.com/mvrahden/go-test/pkg/gotest"

type ShippingTestSuite struct{}

func (s *ShippingTestSuite) TestCost(t *gotest.T) {
	t.It("costs 5 for a small order", func(it *gotest.T) {
		gotest.Equal(it, 5, Cost(10))
	})
}
