package sleeps

import (
	"os"
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type SleepsTestSuite struct{}

func (s *SleepsTestSuite) TestAQuick(t *gotest.T) { gotest.True(t, true) }

// TestBSleeps sleeps through a stop when STOPKEEPS_DIR is set.
func (s *SleepsTestSuite) TestBSleeps(t *gotest.T) {
	gotest.True(t, true)
	if os.Getenv("STOPKEEPS_DIR") != "" {
		time.Sleep(40 * time.Second)
	}
}
