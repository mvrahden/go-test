package stock

import "github.com/mvrahden/go-test/pkg/gotest"

type StockTestSuite struct{}

func (s *StockTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

func (s *StockTestSuite) BeforeEach(t *gotest.T) *Stock {
	return &Stock{Apples: 3}
}

func (s *StockTestSuite) TestSell(t *gotest.T, stock *Stock) {
	stock.Apples -= 1
	gotest.Equal(t, 2, stock.Apples)
}

func (s *StockTestSuite) TestRestock(t *gotest.T, stock *Stock) {
	stock.Apples += 5
	gotest.Equal(t, 8, stock.Apples)
}
