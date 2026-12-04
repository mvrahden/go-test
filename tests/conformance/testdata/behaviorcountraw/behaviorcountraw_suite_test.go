package behaviorcountraw_test

import (
	"testing"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// RawCountTestSuite runs two passing subtests through t.T().Run beside an
// It: a -json run counts 3 behaviors passed, a text run 1.
type RawCountTestSuite struct{}

func (s *RawCountTestSuite) TestIt(t *gotest.T) {
	t.It("passes", func(it *gotest.T) { gotest.True(it, true) })
}

func (s *RawCountTestSuite) TestRaw(t *gotest.T) {
	for _, name := range []string{"one", "two"} {
		t.T().Run(name, func(tt *testing.T) { gotest.True(tt, true) })
	}
}
