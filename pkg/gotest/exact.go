package gotest

import (
	"encoding/json"
	"os"
	"sync"
	"testing"

	"github.com/mvrahden/go-test/internal/protocol"
)

// ExactSelectionVersion advertises callback filtering and positive leaf
// evidence to a runner inspecting this package's exported types.
const ExactSelectionVersion = 1

// Only suite processes receive the literal names. Do not pass them to
// subprocesses started by a test. Missing evidence never certifies a pass.
var exactNames = func() map[string]bool {
	raw, ok := os.LookupEnv(protocol.EnvExact)
	if !ok {
		return nil
	}
	_ = os.Unsetenv(protocol.EnvExact)
	var names []string
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		panic(err)
	}
	selected := make(map[string]bool, len(names))
	for _, name := range names {
		selected[name] = true
	}
	return selected
}()

// testing enters any matching prefix, even an unrelated shorter sibling.
// Check after Go assigns its final name (including duplicate suffixes)
// and before executing an outcome or yielding a row.
func selectedOutcome(tt *testing.T) bool {
	return exactNames == nil || exactNames[tt.Name()]
}

// Native subtests have no managed census. A gotest assertion exposes the
// native handle. Wait for cleanup to see if it attempted any descendants,
// including ones the Go matcher rejected after the assertion.
var nativeExact sync.Map

func observeNative(tt *testing.T) {
	if exactNames == nil || tt == nil || !exactNames[tt.Name()] || subtestsField == nil {
		return
	}
	if _, seen := nativeExact.LoadOrStore(tt, struct{}{}); seen {
		return
	}
	tt.Cleanup(func() {
		nativeExact.Delete(tt)
		if ranSubtests(tt) {
			tt.Attr(protocol.AttrGroup, "true")
		} else {
			tt.Attr(protocol.AttrExactLeaf, "true")
		}
	})
}
