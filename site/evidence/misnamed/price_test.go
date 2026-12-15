package price

import "github.com/mvrahden/go-test/pkg/gotest"

type PriceSuite struct{}

func (s *PriceSuite) TestTotal(t *gotest.T) {
	gotest.Equal(t, 3, 4)
}
