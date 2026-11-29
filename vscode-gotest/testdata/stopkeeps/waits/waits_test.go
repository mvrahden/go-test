package waits

import (
	"os"
	"path/filepath"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type WaitsTestSuite struct{}

func (s *WaitsTestSuite) TestAQuick(t *gotest.T) { gotest.True(t, true) }

// TestBWaits says it waits by a file in STOPKEEPS_DIR and returns when its
// context ends. Without the variable there is nothing to wait for.
func (s *WaitsTestSuite) TestBWaits(t *gotest.T) {
	dir := os.Getenv("STOPKEEPS_DIR")
	if dir == "" {
		t.AssertsBy("nothing to wait for")
		return
	}
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "waiting"), nil, 0o600))
	gotest.True(t, true)
	<-t.Context().Done()
}

func (s *WaitsTestSuite) TestCAfter(t *gotest.T) { gotest.True(t, true) }
