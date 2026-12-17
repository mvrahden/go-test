// Package stock holds two correct tests that fail once they run in parallel.
package stock

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type StockSuite struct {
	suite.Suite
	stock *Stock
}

func (s *StockSuite) SetupTest() { s.stock = &Stock{Apples: 3} }

func (s *StockSuite) TestSell() {
	s.T().Parallel()
	s.stock.Apples -= 1
	s.Equal(2, s.stock.Apples)
}

func (s *StockSuite) TestRestock() {
	s.T().Parallel()
	s.stock.Apples += 5
	s.Equal(8, s.stock.Apples)
}

func TestStock(t *testing.T) { suite.Run(t, new(StockSuite)) }
