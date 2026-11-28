package stdoutgone_test

import (
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// StdoutGoneTestSuite replaces os.Stdout and never puts it back: the binary
// prints its result line nowhere.
type StdoutGoneTestSuite struct{}

func (s *StdoutGoneTestSuite) TestA(t *gotest.T) {
	f, err := os.Open(os.DevNull)
	gotest.NoError(t, err)
	os.Stdout = f
	gotest.Equal(t, 1, 1)
}
