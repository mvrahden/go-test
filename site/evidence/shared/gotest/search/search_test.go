package search

import (
	"example.com/shop/shared/db"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type SearchTestSuite struct {
	Database *db.DatabaseSharedFixture
}

func (s *SearchTestSuite) TestStore(t *gotest.T) {
	gotest.NoError(t, db.Put(s.Database.URL, t.Name(), "search"))
	gotest.Equal(t, "search", gotest.Must(db.Get(s.Database.URL, t.Name())))
}
