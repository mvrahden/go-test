package billing

import (
	"example.com/shop/shared/db"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type BillingTestSuite struct {
	Database *db.DatabaseSharedFixture
}

func (s *BillingTestSuite) TestStore(t *gotest.T) {
	gotest.NoError(t, db.Put(s.Database.URL, t.Name(), "billing"))
	gotest.Equal(t, "billing", gotest.Must(db.Get(s.Database.URL, t.Name())))
}
