package gotestruntime

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvrahden/go-test/internal/control"
)

// reportEnd tells the runner, as tb's last cleanup, that the generated
// function tb runs ended and how, after saying once that the process started
// a program if it did. A process that dies or exits before then reports
// nothing; a send that fails is dropped.
func reportEnd(tb testing.TB) {
	if link == nil {
		return
	}
	tb.Cleanup(func() {
		if line, ok := endOf(tb.Name(), tb.Failed(), tb.Skipped()); ok {
			reportSpawned()
			_ = link.Done(line.Func, line.Ended)
		}
	})
}

// spawnedSaid is set once the runner was told that a program started.
var spawnedSaid atomic.Bool

// reportSpawned says once that this process started a program.
func reportSpawned() {
	if !spawnedSaid.Load() && startedProgram() && spawnedSaid.CompareAndSwap(false, true) {
		_ = link.Spawned()
	}
}

// endOf is the done line of the function named name. A subtest is no
// generated function and has none. A second function of one name in a binary
// reads name#01 and reports as the first; failed wins over skipped.
func endOf(name string, failed, skipped bool) (line control.Line, ok bool) {
	if strings.Contains(name, "/") {
		return control.Line{}, false
	}
	name, _, _ = strings.Cut(name, "#")
	ended := control.EndedOK
	switch {
	case failed:
		ended = control.EndedFailed
	case skipped:
		ended = control.EndedSkipped
	}
	return control.Line{Kind: control.Done, Func: control.FuncID(name), Ended: ended}, true
}
