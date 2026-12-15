package cart

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type CartSuite struct{ suite.Suite }

func (s *CartSuite) TestSmallOrder() {
	s.Equal(50.0, Total(50))
}

func (s *CartSuite) TestDiscount() {
	s.Equal(180.0, Total(200))
}

func TestCart(t *testing.T) { suite.Run(t, new(CartSuite)) }
