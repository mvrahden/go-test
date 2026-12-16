// Ring 0: raw checks only, so a broken assertion engine cannot pass its own
// tests. No gotest.* assertion may appear in this file or its siblings that
// carry this header.
package gotestruntime_test //nolint:fail-guard // ring 0: raw checks only, never a gotest assertion

import (
	"os"
	"syscall"

	"github.com/mvrahden/go-test/pkg/gotest"
	"github.com/mvrahden/go-test/pkg/gotestruntime"
)

// SpawnedUnreapedTestSuite: a child not reaped yet counts. It is started
// with ForkExec, which reaps no probe child of its own as os/exec's first
// start does, in a process of its own.
type SpawnedUnreapedTestSuite struct{}

func (s *SpawnedUnreapedTestSuite) TestSeesAChildNotReaped(t *gotest.T) {
	mustFalse(t, gotestruntime.ExportStartedProgram(), "a child seen before any started")
	self, err := os.Executable()
	mustEqual(t, nil, err)
	pid, err := syscall.ForkExec(self, []string{self, "-test.run=^$"}, &syscall.ProcAttr{Env: childEnv(), Files: []uintptr{0, 1, 2}})
	mustEqual(t, nil, err)
	mustTrue(t, gotestruntime.ExportStartedProgram(), "a child not reaped yet is not seen")
	var ws syscall.WaitStatus
	_, err = syscall.Wait4(pid, &ws, 0, nil)
	mustEqual(t, nil, err)
	mustTrue(t, gotestruntime.ExportStartedProgram(), "a child reaped is not seen")
}
