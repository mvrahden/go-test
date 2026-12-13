//go:build unix

package gotestrunner_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// longRaw writes the stream of a suite that logs 120 KiB under one test:
// more than a converter's pipe and the copy in hand take together.
func longRaw(t *gotest.T) string {
	var b bytes.Buffer
	b.WriteString("\x16=== RUN   TestLong\n")
	for i := range 1200 {
		fmt.Fprintf(&b, "    long_test.go:9: %04d %090d\n", i, 0)
	}
	b.WriteString("\x16--- PASS: TestLong (0.00s)\n\x16PASS\n")
	path := filepath.Join(t.TempDir(), "long.raw")
	gotest.NoError(t, os.WriteFile(path, b.Bytes(), 0o600))
	return path
}

func (s *RelayConverterTestSuite) TestAConverterSlowToReadLosesNothing(t *gotest.T, ctx *converterCtx) {
	var result gotestrunner.SuiteResult
	wait := gotest.Go(t, func() {
		result = relayed(t.Context(), longRaw(t), 0, "example.com/relay/slow")
	})
	converter := ctx.converter(t)
	gotest.NoError(t, converter.Signal(syscall.SIGSTOP))
	// Past the delay after which the suite's output is no longer read.
	time.Sleep(gotestrunner.OutputDrainDelay + 2*time.Second)
	gotest.NoError(t, converter.Signal(syscall.SIGCONT))
	wait()

	t.When("the converter reads nothing until past the drain delay after the suite exited", func(w *gotest.T) {
		w.It("converts the whole stream, its verdict and its last line", func(it *gotest.T) {
			gotest.Contains(it, string(result.Stdout), `"Action":"pass","Package":"example.com/relay/slow","Test":"TestLong"`)
			gotest.Contains(it, string(result.Stdout), `long_test.go:9: 1199 `)
			gotest.Equal(it, 0, result.ExitCode)
		})
		w.It("says nothing on the suite's stderr", func(it *gotest.T) {
			gotest.Empty(it, string(result.Stderr))
		})
	})
}

func (s *RelayConverterTestSuite) TestAConverterThatNeverReadsIsReplaced(t *gotest.T, ctx *converterCtx) {
	defer gotestrunner.ExportSetConverterFeedBound(time.Second)()
	var result gotestrunner.SuiteResult
	wait := gotest.Go(t, func() {
		result = relayed(t.Context(), longRaw(t), 0, "example.com/relay/slow")
	})
	converter := ctx.converter(t)
	gotest.NoError(t, converter.Signal(syscall.SIGSTOP))
	began := time.Now()
	wait()
	took := time.Since(began)

	t.When("the converter has not taken the suite's output within the bound after it ended", func(w *gotest.T) {
		w.It("is killed at the bound, not at the drain delay", func(it *gotest.T) {
			gotest.Less(it, took, gotestrunner.OutputDrainDelay)
		})
		w.It("converts the whole stream again", func(it *gotest.T) {
			gotest.Contains(it, string(result.Stdout), `"Action":"pass","Package":"example.com/relay/slow","Test":"TestLong"`)
			gotest.Contains(it, string(result.Stdout), `long_test.go:9: 1199 `)
		})
		w.It("says so on the suite's stderr", func(it *gotest.T) {
			gotest.Equal(it, "gotest: example.com/relay/slow TestRelayed: the converter ended early (it had not taken the suite's output 1s after it ended, and was killed); the suite's output was converted again\n", string(result.Stderr))
		})
	})
}
