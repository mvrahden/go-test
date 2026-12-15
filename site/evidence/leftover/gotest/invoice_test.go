package invoice

import "github.com/mvrahden/go-test/pkg/gotest"

var rate = 0

type RatesTestSuite struct{}

func (s *RatesTestSuite) TestSetsRate(t *gotest.T) {
	rate = 19
	gotest.Equal(t, 19, rate)
}

type InvoiceTestSuite struct{}

func (s *InvoiceTestSuite) TestAddsTax(t *gotest.T) {
	gotest.Equal(t, 119, 100+rate)
}
