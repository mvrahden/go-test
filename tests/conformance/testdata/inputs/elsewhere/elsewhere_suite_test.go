package elsewhere_test

import (
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type ElsewhereTestSuite struct{}

func (s *ElsewhereTestSuite) TestReadsSharedData(t *gotest.T) {
	data, err := os.ReadFile("../shared/data.txt")
	gotest.NoError(t, err)
	gotest.Equal(t, "ok\n", string(data))
	_, err = os.ReadFile(os.DevNull)
	gotest.NoError(t, err)
	_, err = os.Stat("../..") // above the module
	gotest.NoError(t, err)
}
