//go:build unix

package cli_test

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// The wrapper runs the binary without the runner's channel: nothing says
// hello, and only the result line says the suite ran.
func (s *CLISuiteReportTestSuite) TestASuiteProcessThatSaysNoHello(t *gotest.T) {
	wrap := filepath.Join(t.TempDir(), "drop3.sh")
	gotest.NoError(t, os.WriteFile(wrap, []byte("#!/bin/sh\nexec \"$@\" 3<&-\n"), 0o700)) //nolint:gosec // G306: an executable
	run, err := testkit.RunCLIWithEnv(t.Context(), ".", inCache(t.TempDir(), "GOTEST_CI=0"), "-exec", wrap, "../testdata/clireport/nonewline/")
	gotest.NoError(t, err)
	t.When("a text run's suite, under an -exec wrapper that closes descriptor 3, ends stdout without a newline", func(w *gotest.T) {
		w.It("passes with exit 0 and no census failure", func(it *gotest.T) {
			gotest.Equal(it, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
			gotest.NotContains(it, run.Stderr, "census")
			gotest.NotContains(it, run.Stderr, "runtime older than")
		})
	})
}

// The wrapper says hello with version 1 for the suite and runs it without
// the channel, as a runtime older than the report says and nothing else. The
// suite's stdout holds no result line at all: only the hello counts it.
func (s *CLISuiteReportTestSuite) TestASuiteProcessThatSaysHelloWithVersion1(t *gotest.T) {
	wrap := filepath.Join(t.TempDir(), "hello1.sh")
	gotest.NoError(t, os.WriteFile(wrap, []byte("#!/bin/sh\nprintf 'hello 1 %s\\n' \"$$\" >&3\nunset GOTEST_CONTROL\nexec \"$@\" 3<&-\n"), 0o700)) //nolint:gosec // G306: an executable
	env := inCache(t.TempDir(), "GOTEST_CI=0")
	old, err := testkit.RunCLIWithEnv(t.Context(), ".", env, "-exec", wrap, "../testdata/clireport/stdoutcut/")
	gotest.NoError(t, err)
	plain, err := testkit.RunCLIWithEnv(t.Context(), ".", env, "../testdata/clireport/stdoutcut/")
	gotest.NoError(t, err)

	const note = "note: 1 suite process(es) ran on a gotest runtime older than v1.42.0, which reports no census of what a text run ran, no test that passes without an assertion, and stops an Each table at its first failing row — update github.com/mvrahden/go-test in go.mod\n"
	t.When("a text run's suite process says hello with version 1 and ends stdout without a newline", func(w *gotest.T) {
		w.It("passes with exit 0 and no census failure", func(it *gotest.T) {
			gotest.Equal(it, 0, old.Exit, "stdout: %s\nstderr: %s", old.Stdout, old.Stderr)
			gotest.NotContains(it, old.Stderr, "FAIL: census") // the note names the census
		})
		w.It("says once on stderr that 1 suite process ran on a runtime older than v1.42.0", func(it *gotest.T) {
			gotest.Equal(it, 1, strings.Count(old.Stderr, note))
			gotest.Equal(it, "gotest: PASS exit 0 | packages: 1 passed, 0 failed, 0 skipped", lastLine(old.Stderr))
		})
		w.It("a run whose suite process reports says nothing of an older runtime", func(it *gotest.T) {
			gotest.Equal(it, 0, plain.Exit)
			gotest.NotContains(it, plain.Stderr, "runtime older than")
		})
	})
}
