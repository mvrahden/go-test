// Package helpers holds the helpers another package of the module calls.
package helpers

import (
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// RegisterCleanup registers a Cleanup behind the suite's back.
func RegisterCleanup(t *gotest.T) {
	t.T().Cleanup(func() {})
}

// QuietCleanup does the same under a nolint comment.
func QuietCleanup(t *gotest.T) {
	t.T().Cleanup(func() {}) //nolint:suite-lifecycle // the suppression under test
}

// AssertRoundTrip asserts on the t it is handed.
func AssertRoundTrip(t *gotest.T, in string) { gotest.Equal(t, in, in) }

// AddSeeds seeds the target it is handed.
func AddSeeds(f *gotest.F) { f.Add("seed") }

// Stamp reads the clock.
func Stamp() int64 { return time.Now().UnixNano() }

// Setup prepares a benchmark and never loops.
func Setup(b *gotest.B) { b.ReportAllocs() }
