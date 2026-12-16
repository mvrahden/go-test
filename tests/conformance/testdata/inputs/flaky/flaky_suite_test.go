package flaky_test

import (
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type FlakyTestSuite struct{}

// TestFailsBesideAMarker fails while a file sits beside the module, which
// is outside it and so no input.
func (s *FlakyTestSuite) TestFailsBesideAMarker(t *gotest.T) {
	_, err := os.Stat("../../flaky-marker")
	gotest.Error(t, err)
}
