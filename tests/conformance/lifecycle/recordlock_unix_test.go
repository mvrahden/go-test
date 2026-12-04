//go:build unix

package lifecycle_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// recordWaits is what a run says when its record waits, up to the lock's path.
const recordWaits = "gotest: the run's record waits for "

// recordLock is the one record lock under cache, "" for none or several.
func recordLock(cache string) string {
	locks, _ := filepath.Glob(filepath.Join(cache, "runs", "*", "lock"))
	if len(locks) != 1 {
		return ""
	}
	return locks[0]
}

// holdLock takes path's flock and returns its release.
func holdLock(t *gotest.T, path string) (release func()) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644) //nolint:gosec // G302, G304: the lock file a run made, with its mode
	gotest.NoError(t, err)
	gotest.NoError(t, syscall.Flock(int(f.Fd()), syscall.LOCK_EX))
	return func() { _ = f.Close() }
}

// said waits until r's stderr holds text or r ended; false after 60s scaled.
func (c *crossRuns) said(r *crossRun, text string) bool {
	for deadline := time.Now().Add(testkit.Scaled(60 * time.Second)); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if strings.Contains(r.stderr.String(), text) {
			return true
		}
		if isClosed(r.done) {
			return strings.Contains(r.stderr.String(), text)
		}
	}
	return false
}

// kept counts the records of cache's one history.
func kept(cache string) int {
	records, _ := filepath.Glob(filepath.Join(cache, "runs", "*", "history", "*.json"))
	return len(records)
}

// isClosed reports whether done is closed, without waiting.
func isClosed(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func (s *CrossRunTestSuite) TestTheRecordsHeldWhileARunEnds(t *gotest.T) {
	c := s.newRuns(t)
	first := c.start(t, "first", nil, "../testdata/crossrun/other/")
	firstExit := c.ended(first, testkit.Scaled(90*time.Second))
	lock := recordLock(c.cache)
	release := holdLock(t, lock)
	second := c.start(t, "second", nil, "-json", "../testdata/crossrun/other/")
	waited := c.said(second, recordWaits)
	endedHeld := isClosed(second.done)
	release()
	secondExit := c.ended(second, testkit.Scaled(30*time.Second))
	records := kept(c.cache)

	t.When("a run ends while another process holds its checkout's record lock, and the lock is then released", func(w *gotest.T) {
		w.It("says once on stderr that its record waits, naming the lock's path, and nothing of it in the -json stream", func(it *gotest.T) {
			gotest.Equal(it, 0, firstExit)
			gotest.True(it, waited, "stderr: %s", second.stderr)
			gotest.Equal(it, 1, strings.Count(second.stderr.String(), recordWaits+lock+", which another process holds\n"))
			gotest.NotContains(it, second.stdout.String(), "record waits")
		})
		w.It("records the run once the lock is free and exits 0", func(it *gotest.T) {
			gotest.False(it, endedHeld)
			gotest.Equal(it, 0, secondExit, "stderr: %s", second.stderr)
			gotest.Equal(it, 2, records)
			gotest.NotContains(it, second.stderr.String(), "is not recorded")
		})
	})
}

func (s *CrossRunTestSuite) TestStoppedWhileItsRecordWaits(t *gotest.T) {
	c := s.newRuns(t)
	first := c.start(t, "first", nil, "../testdata/crossrun/other/")
	firstExit := c.ended(first, testkit.Scaled(90*time.Second))
	gotest.Equal(t, 0, firstExit, "stderr: %s", first.stderr)
	lock := recordLock(c.cache)
	last := filepath.Join(filepath.Dir(lock), "last.json")
	before, err := os.ReadFile(last) //nolint:gosec // G304: the record the first run wrote
	gotest.NoError(t, err)
	release := holdLock(t, lock)
	second := c.start(t, "second", nil, "../testdata/crossrun/other/")
	waited := c.said(second, recordWaits)
	signalErr := testkit.Interrupt(second.cmd, second.tree)
	// The lock is still held: a run that waits on regardless never ends here.
	secondExit := c.ended(second, testkit.Scaled(30*time.Second))
	after, err := os.ReadFile(last) //nolint:gosec // G304: the record the first run wrote
	gotest.NoError(t, err)
	records := kept(c.cache)
	release()

	t.When("a run whose record waits for its checkout's record lock is interrupted", func(w *gotest.T) {
		w.It("says the run is not recorded and ends with its closing line and exit 0, the lock still held", func(it *gotest.T) {
			gotest.True(it, waited)
			gotest.NoError(it, signalErr)
			gotest.Equal(it, 0, secondExit, "stderr: %s", second.stderr)
			gotest.Contains(it, second.stderr.String(), "gotest: the run is not recorded for --failed: stopped while waiting for "+lock+"\n")
			gotest.Contains(it, second.stderr.String(), "gotest: PASS exit 0 | tests: 1 passed, 0 failed, 0 skipped, 0 not run | packages: 1 passed, 0 failed, 0 skipped\n")
		})
		w.It("leaves the checkout's last record and its history as they were", func(it *gotest.T) {
			gotest.Equal(it, string(before), string(after))
			gotest.Equal(it, 1, records)
		})
	})
}
