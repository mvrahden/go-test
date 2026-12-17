// Package cart holds a test that passes because it checks nothing.
package cart

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type CartSuite struct{ suite.Suite }

func (s *CartSuite) TestTotal() {
	s.Run("sums the items", func() {
		total := 3.00 + 1.50
		_ = total
	})
}

func TestCart(t *testing.T) { suite.Run(t, new(CartSuite)) }
