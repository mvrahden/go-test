package seeds_test

import (
	"fmt"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// SeedsPrintTestSuite holds a fuzz target alone, whose seed run prints
// without a newline.
type SeedsPrintTestSuite struct{}

func (s *SeedsPrintTestSuite) FuzzF(f *gotest.F) {
	f.Add("a")
	f.Fuzz(func(t *gotest.T, v string) {
		fmt.Print("seed")
		gotest.True(t, len(v) >= 0)
	})
}
