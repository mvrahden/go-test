// Package price holds a suite nobody runs: no test function calls suite.Run.
package price

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type PriceSuite struct{ suite.Suite }

func (s *PriceSuite) TestTotal() {
	s.Equal(3, 4)
}

func TestRounding(t *testing.T) {}
