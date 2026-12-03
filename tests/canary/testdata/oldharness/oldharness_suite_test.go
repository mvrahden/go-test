// Package oldharness is a suite under the harness gotest v1.18 to v1.31
// generated, which calls RunSetup rather than OpenSuite; its hooks and its
// method mark that they ran.
package oldharness

import (
	"os"
	"path/filepath"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// OldHarnessTestSuite marks its hooks and its method.
type OldHarnessTestSuite struct{}

func mark(event string) {
	f, err := os.OpenFile(filepath.Join(os.Getenv("GOTEST_CANARY_DIR"), "oldharness"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(event + "\n")
}

func (s *OldHarnessTestSuite) BeforeAll(t *gotest.T) { mark("BeforeAll") }

func (s *OldHarnessTestSuite) AfterAll(t *gotest.T) { mark("AfterAll") }

func (s *OldHarnessTestSuite) TestRuns(t *gotest.T) {
	mark("TestRuns")
	gotest.NotEmpty(t, os.Getenv("GOTEST_CANARY_DIR"))
}
