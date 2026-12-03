// Package oldcli is a suite an older gotest CLI starts: its BeforeAll and its
// method mark that they ran.
package oldcli

import (
	"os"
	"path/filepath"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// OldCLITestSuite marks BeforeAll and its method.
type OldCLITestSuite struct{}

func mark(event string) {
	f, err := os.OpenFile(filepath.Join(os.Getenv("GOTEST_CANARY_DIR"), "markers"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(event + "\n")
}

func (s *OldCLITestSuite) BeforeAll(t *gotest.T) { mark("BeforeAll") }

func (s *OldCLITestSuite) AfterAll(t *gotest.T) {}

func (s *OldCLITestSuite) TestRuns(t *gotest.T) {
	mark("TestRuns")
	gotest.NotEmpty(t, os.Getenv("GOTEST_CANARY_DIR"))
}
