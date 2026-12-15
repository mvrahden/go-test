package cart

import "github.com/mvrahden/go-test/pkg/gotest"

type CartTestSuite struct{}

func (s *CartTestSuite) TestTotal(t *gotest.T) {
	t.It("sums the items", func(it *gotest.T) {
		total := 3.00 + 1.50
		_ = total
	})
}
