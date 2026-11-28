package testmain_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// TestMain exits with m.Run's result, as a TestMain must.
func TestMain(m *testing.M) { os.Exit(m.Run()) }

// WrappedMainTestSuite ends stdout without a newline under a TestMain.
type WrappedMainTestSuite struct{}

func (s *WrappedMainTestSuite) TestA(t *gotest.T) {
	fmt.Print("x")
	gotest.Equal(t, 1, 1)
}
