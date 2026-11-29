package died

import (
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type DiedTestSuite struct{}

func (s *DiedTestSuite) TestAFine(t *gotest.T) { gotest.True(t, true) }

// TestBQuits ends the process under itself: it gets no verdict.
func (s *DiedTestSuite) TestBQuits(t *gotest.T) {
	gotest.True(t, true)
	os.Exit(3)
}
