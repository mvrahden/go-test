package users

import (
	"example.com/shop/shared/db"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type UsersTestSuite struct {
	Database *db.DatabaseSharedFixture
}

func (s *UsersTestSuite) TestStore(t *gotest.T) {
	gotest.NoError(t, db.Put(s.Database.URL, t.Name(), "users"))
	gotest.Equal(t, "users", gotest.Must(db.Get(s.Database.URL, t.Name())))
}
