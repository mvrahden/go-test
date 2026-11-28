// Ring 0: raw checks only, as canary_suite_test.go says.
package canary_test //nolint:fail-guard // ring 0: raw checks only, never a gotest assertion

import (
	"bytes"
	"errors"
	"os/exec"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// textRun runs the CLI's text run over a fixture and returns how it ended.
func (s *CanaryTestSuite) textRun(t *gotest.T, fixture string) (stderr string, err error) {
	cmd := exec.Command(s.binary, "--agent=false", "./testdata/"+fixture+"/") //nolint:gosec // G204: controlled binary with fixed args
	cmd.Env = childEnv(t.TempDir())
	var stdout, errw bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &errw
	err = cmd.Run()
	return errw.String(), err
}

// A text run counts a suite by what its process reported: the result line
// this one's output hides is not needed.
func (s *CanaryTestSuite) TestASuiteHidingItsResultLineIsCounted(t *gotest.T) {
	t.AssertsBy(rawCheck)
	if stderr, err := s.textRun(t, "report"); err != nil {
		t.Errorf("report: the run ended with %v, want exit 0\nstderr:\n%s", err, stderr)
	}
}

// A suite its guard skips reports its end too.
func (s *CanaryTestSuite) TestAGuardedSuiteThatPrintsIsCounted(t *gotest.T) {
	t.AssertsBy(rawCheck)
	if stderr, err := s.textRun(t, "reportguard"); err != nil {
		t.Errorf("reportguard: the run ended with %v, want exit 0\nstderr:\n%s", err, stderr)
	}
}

// A failed test under a TestMain that exits 0 fails the run: the suite
// process reported its function failed.
func (s *CanaryTestSuite) TestAFailureUnderExit0FailsTheRun(t *gotest.T) {
	t.AssertsBy(rawCheck)
	stderr, err := s.textRun(t, "reportexit0")
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Errorf("reportexit0: the run ended with %v, want exit 1\nstderr:\n%s", err, stderr)
	}
}
