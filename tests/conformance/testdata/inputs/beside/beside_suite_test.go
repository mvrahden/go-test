package beside_test

import (
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type BesideTestSuite struct{}

func (s *BesideTestSuite) TestReadsTheSchema(t *gotest.T) {
	data, err := os.ReadFile("schema.sql")
	gotest.NoError(t, err)
	gotest.Contains(t, string(data), "CREATE")
}
