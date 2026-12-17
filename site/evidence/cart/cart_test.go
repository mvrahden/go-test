package cart

import "github.com/mvrahden/go-test/pkg/gotest"

type CartTestSuite struct{}

func (s *CartTestSuite) TestTotal(t *gotest.T) {
	t.It("adds two apples", func(it *gotest.T) {
		gotest.Equal(it, 3.00, Total("apple", "apple"))
	})
	t.It("adds different items", func(it *gotest.T) {
		gotest.Equal(it, 4.50, Total("apple", "bread"))
	})
}
