// Ring 0: raw checks only, so a broken assertion engine cannot pass its own
// tests. No gotest.* assertion may appear in this file or its siblings that
// carry this header. Whether a suite process started a program decides
// whether --changed may trust what its test log names.
package gotestruntime_test //nolint:fail-guard // ring 0: raw checks only, never a gotest assertion

import (
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/mvrahden/go-test/internal/control"
	"github.com/mvrahden/go-test/pkg/gotest"
	"github.com/mvrahden/go-test/pkg/gotestruntime"
)

// SpawnedTestSuite: the runtime tells whether its process started a
// program. Its one method is this process's only child: the suite runs in
// a process of its own.
type SpawnedTestSuite struct{}

// childEnv is this process's environment without its channel.
func childEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, control.Env+"=") })
}

func (s *SpawnedTestSuite) TestSaysWhenAProgramStarted(t *gotest.T) {
	mustFalse(t, gotestruntime.ExportStartedProgram(), "a child seen before any started")
	self, err := os.Executable()
	mustEqual(t, nil, err)
	cmd := exec.Command(self, "-test.run=^$")
	cmd.Env = childEnv()
	mustEqual(t, nil, cmd.Run())
	mustTrue(t, gotestruntime.ExportStartedProgram(), "a child reaped is not seen")
}
