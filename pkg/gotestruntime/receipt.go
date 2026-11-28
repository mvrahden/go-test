package gotestruntime

import (
	"strings"
	"testing"

	"github.com/mvrahden/go-test/internal/control"
)

// reportEnd tells the runner, as tb's last cleanup, that the generated
// function tb runs ended and how. A process that dies or exits before then
// reports nothing; a send that fails is dropped.
func reportEnd(tb testing.TB) {
	if link == nil {
		return
	}
	tb.Cleanup(func() {
		if line, ok := endOf(tb.Name(), tb.Failed(), tb.Skipped()); ok {
			_ = link.Done(line.Func, line.Ended)
		}
	})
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
