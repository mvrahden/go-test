// Package invoice holds a suite that passes on what another suite left behind.
package invoice

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

var rate = 0

type RatesSuite struct{ suite.Suite }

func (s *RatesSuite) TestSetsRate() {
	rate = 19
	s.Equal(19, rate)
}

type InvoiceSuite struct{ suite.Suite }

func (s *InvoiceSuite) TestAddsTax() {
	s.Equal(119, 100+rate)
}

func TestRates(t *testing.T)   { suite.Run(t, new(RatesSuite)) }
func TestInvoice(t *testing.T) { suite.Run(t, new(InvoiceSuite)) }
