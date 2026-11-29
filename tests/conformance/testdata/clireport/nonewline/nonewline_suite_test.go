package nonewline_test

import (
	"fmt"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// NoNewlineTestSuite ends stdout without a newline: the binary's result line
// follows on the same line.
type NoNewlineTestSuite struct{}

func (s *NoNewlineTestSuite) TestA(t *gotest.T) {
	fmt.Print("progress: 100%")
	gotest.Equal(t, 1, 1)
}
