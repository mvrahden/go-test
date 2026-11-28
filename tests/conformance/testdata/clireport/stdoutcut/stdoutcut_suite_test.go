package stdoutcut_test

import (
	"fmt"
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// StdoutCutTestSuite ends stdout without a newline and replaces os.Stdout:
// the binary's result line is printed nowhere, not even behind its output.
type StdoutCutTestSuite struct{}

func (s *StdoutCutTestSuite) TestA(t *gotest.T) {
	fmt.Print("progress: 100%")
	f, err := os.Open(os.DevNull)
	gotest.NoError(t, err)
	os.Stdout = f
	gotest.Equal(t, 1, 1)
}
