//go:build unix

package cli_test

import (
	"os"
	"path/filepath"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// The wrapper says hello with version 2 for the suite and runs it without
// the channel, as a runtime that names no skipped test says.
func (s *CLIBehaviorsTestSuite) TestASuiteProcessThatSaysHelloWithVersion2(t *gotest.T) {
	wrap := filepath.Join(t.TempDir(), "hello2.sh")
	gotest.NoError(t, os.WriteFile(wrap, []byte("#!/bin/sh\nprintf 'hello 2 %s\\n' \"$$\" >&3\nunset GOTEST_CONTROL\nexec \"$@\" 3<&-\n"), 0o700)) //nolint:gosec // G306: an executable
	cache := t.TempDir()
	run, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(cache, "GOTEST_AGENT=0", "GOTEST_CI=0"), "-exec", wrap, "../testdata/passing/")
	gotest.NoError(t, err)
	gotest.Equal(t, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
	raw, _ := recordedResult(t, cache)

	t.When("a text run's suite process says hello with version 2", func(w *gotest.T) {
		w.It("records no behaviors", func(it *gotest.T) {
			gotest.Contains(it, raw, "Packages")
			gotest.NotContains(it, raw, "Behaviors")
		})
		w.It("ends stderr with a closing line that counts no tests", func(it *gotest.T) {
			gotest.Equal(it, "gotest: PASS exit 0 | packages: 1 passed, 0 failed, 0 skipped", lastLine(run.Stderr))
		})
	})
}
