package orders

import (
	"example.com/shop/shared/db"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type OrdersTestSuite struct {
	Database *db.DatabaseSharedFixture // started once for all packages
}

func (s *OrdersTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

// Every test gets a customer of its own.
func (s *OrdersTestSuite) BeforeEach(t *gotest.T) *Orders {
	return New(s.Database.URL, t.Name())
}

func (s *OrdersTestSuite) TestPlace(t *gotest.T, orders *Orders) {
	gotest.NoError(t, orders.Place())
	gotest.Equal(t, "placed", orders.Status())
}

func (s *OrdersTestSuite) TestCancel(t *gotest.T, orders *Orders) {
	gotest.NoError(t, orders.Place())
	gotest.NoError(t, orders.Cancel())
	gotest.Equal(t, "cancelled", orders.Status())
}
