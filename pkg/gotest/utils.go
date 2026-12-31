package gotest

import (
	"fmt"
	"iter"
	"reflect"
	"runtime"
	"strconv"
	"sync"
	"testing"

	"github.com/mvrahden/go-test/internal/callsite"
	"github.com/mvrahden/go-test/internal/setupwaits"
	"github.com/mvrahden/go-test/pkg/gotest/internal/assert"
)

// Each iterates over entries as sub-tests, yielding a fresh *T and the entry for each.
// A failing assertion on the row's T fails the row and returns, so the row
// goes on and the next row still runs. FailNow or Skipf on it ends the method
// there, as Go cannot resume a range-over-func loop whose body left early.
// A row that panics after it failed ends the method as failed; one that had
// not failed panics on, as the method's body would. It panics on a T with no
// *testing.T, as It and When do.
func Each[E any](t *T, entries []E) iter.Seq2[*T, E] {
	if t.t == nil {
		panic("gotest: Each is unavailable in benchmark/fuzz lifecycle hooks")
	}
	t.refuseInBubble("Each")
	if t.refuseBubbled("Each") {
		return func(func(*T, E) bool) {}
	}
	return func(yield func(*T, E) bool) {
		for i, entry := range entries {
			name := eachEntryName(reflect.ValueOf(entry), i)
			if !eachRun(t, name, entry, len(entries)-i-1, yield) {
				break
			}
		}
	}
}

// eachRun creates a named subtest and calls yield from the calling goroutine
// (not the subtest goroutine). This satisfies Go's range-over-func contract
// that yield must be called from the same goroutine as the iterator.
func eachRun[E any](parent *T, name string, entry E, rest int, yield func(*T, E) bool) bool {
	ready := make(chan *testing.T, 1)
	done := make(chan struct{})
	finished := make(chan struct{})

	parent.opens()
	by := parent.declared()
	go func() {
		parent.t.Run(name, func(tt *testing.T) {
			if !selectedOutcome(tt) {
				return
			}
			openCensus(tt, by)
			ready <- tt
			<-done
		})
		close(finished)
	}()

	// t.Run does not always run the closure: a subtest filtered out by
	// -run/-skip, or suppressed after -failfast tripped, returns immediately.
	// Waiting on ready alone deadlocked the binary until -test.timeout killed
	// it — with no AfterAll and no fixture teardown — the moment anyone reran
	// a single table entry by name. Observe testing instead of assuming it:
	// finished-first means this entry was not selected, so skip it and let the
	// iteration continue, exactly as go test treats the subtest.
	var tt *testing.T
	select {
	case tt = <-ready:
	case <-finished:
		return true
	}

	// goexited stays true when yield leaves via runtime.Goexit — a FailNow
	// or SkipNow inside the entry. A panic is tracked separately: the two must
	// not be confused, because the Goexit branch below would discard an
	// in-flight panic instead of letting it propagate.
	goexited := true
	var captured *capturedPanic
	var site string // the user's line the row panicked at
	var result bool

	// Deferred, so the subtest is released and awaited even when yield leaves
	// via Goexit — that unwinds straight past the inner closure below. A body
	// that left early cannot be resumed: Go's range-over-func refuses to go
	// on after the loop body exited abnormally. So the Goexit carries on into
	// the method with the row's verdict — failed, or skipped with its reason —
	// instead of reaching the testing package as a bare Goexit, which it
	// reports as a failure.
	defer func() {
		// Before the row's subtest is released: it can still be written to.
		ended := rowPanicked(tt, captured, site)
		close(done)
		<-finished
		if ended {
			logAtUser(parent.t, rowPanicEnded(name, rest))
			parent.t.FailNow()
		}
		if captured != nil {
			panic(captured)
		}
		switch {
		case !goexited:
		case tt.Failed():
			parent.t.FailNow()
		case tt.Skipped():
			logAtUser(parent.t, "skipped at row "+name)
			parent.t.SkipNow()
		case parent.t.Failed():
			parent.t.FailNow() // the row ended the method on the method's own T
		case parent.t.Skipped():
			parent.t.SkipNow()
		default:
			logAtUser(parent.t, "row "+name+" left through runtime.Goexit without a verdict")
			parent.t.FailNow()
		}
	}()

	func() {
		defer func() {
			v := recover()
			if v != nil {
				site = userLine()
			}
			captured = capturedFrom(v, "Each entry")
		}()
		row := parent.sub(tt)
		row.soft = true
		result = yield(row, entry)
		goexited = false
	}()
	return result
}

// rowPanicked voids the count of a row whose body panicked and reports
// whether the panic ends only its method: the row had failed. It then says
// the panic on the row, which is still running.
func rowPanicked(tt *testing.T, captured *capturedPanic, site string) bool {
	if captured == nil {
		return false
	}
	voidCount(tt)
	if !tt.Failed() {
		return false
	}
	fmt.Fprintln(tt.Output(), located(site, fmt.Sprintf("panic after the row failed: %v", captured.Unwrap())))
	return true
}

// rowPanicEnded is the method's line for a row that panicked after it failed.
func rowPanicEnded(name string, rest int) string {
	msg := "ended at row " + name + ": it panicked after it failed"
	if rest > 0 {
		msg += "; rows after it not run: " + strconv.Itoa(rest)
	}
	return msg
}

// located prefixes msg with the line at, when there is one.
func located(at, msg string) string {
	if at == "" {
		return msg
	}
	return at + ": " + msg
}

// logAtUser logs msg on tb at the innermost line of the user's on the stack:
// while a Goexit unwinds, Logf would name a frame of the runtime's.
func logAtUser(tb testing.TB, msg string) { fmt.Fprintln(tb.Output(), located(userLine(), msg)) }

// userFrame reports whether f is the user's: not gotest's, not a generated
// harness's and not the standard library's.
func userFrame(f *runtime.Frame) bool {
	return !assert.IsGotestSource(f.File) && !assert.IsGeneratedBridge(f.File) && !callsite.IsStd(f.Function, f.File)
}

func formatFrame(f *runtime.Frame) string { return callsite.Format(f.File, f.Line) }

func eachEntryName(v reflect.Value, index int) string {
	if v.Kind() == reflect.Struct {
		for _, field := range []string{"Desc", "Name"} {
			f := v.FieldByName(field)
			if f.IsValid() && f.Kind() == reflect.String && f.String() != "" {
				return f.String()
			}
		}
	}
	return fmt.Sprintf("#%d", index)
}

// Must extracts the value from a (value, error) or (value, bool) pair, panicking on failure.
func Must[T any](val T, ok any) T {
	switch v := ok.(type) {
	case nil:
		return val
	case bool:
		if v {
			return val
		}
		panic("Must: got false")
	case error:
		panic(fmt.Sprintf("Must: got error: %v", v))
	default:
		panic(fmt.Sprintf("Must: unsupported ok type %T", v))
	}
}

// Go runs fn on a new goroutine and returns a function that waits for it.
//
// A panic in a goroutine the test starts itself is unrecoverable: Go terminates
// the whole process without running any other goroutine's deferred work, so no
// AfterEach, no AfterAll and no fixture teardown happens, and the panic is
// attributed to nothing in particular. There is no way for a framework to guard
// a goroutine it did not create — so this creates it for you, captures the panic
// with the stack from where it happened, and re-raises it on the test's own
// goroutine, where the testing package handles it like any other test panic.
//
// For work that finishes on its own, wait for it where you want the panic to
// surface:
//
//	wait := gotest.Go(t, func() { report = build(input) })
//	defer wait()
//
// For a goroutine that runs until something stops it — a server, a poller —
// do not wait inside the test. The wait is registered as test cleanup, which
// runs after AfterEach and after any later t.Cleanup, so whatever stops the
// goroutine has already run by the time anything waits for it:
//
//	gotest.Go(t, func() { srv.Serve(l) })   // AfterEach closes l
//
// A `defer wait()` here would deadlock instead: the test's own defers run
// before AfterEach, so it would wait for a goroutine nothing has stopped yet.
//
// In BeforeAll the wait is drained after AfterAll instead, so a goroutine
// that serves the whole suite is stopped by AfterAll before anything waits
// for it. That holds for the hook's T and every T derived from it: When, It,
// Each rows, NewTWithDeadline, and a T wrapped around a hook's *testing.T.
//
// A FailNow in fn — a fatal gotest assertion — exits the goroutine, not the
// test; the wait turns it into a FailNow on the caller, so the test does not go
// on as if fn had finished. A SkipNow in fn skips the test at the wait.
//
// Calling the returned function more than once is safe.
func Go(t *T, fn func()) (wait func()) {
	t.refuseInBubble("Go")
	done := make(chan struct{})
	var captured *capturedPanic
	var returned bool

	go func() {
		defer close(done)
		defer func() {
			captured = capturedFrom(recover(), "goroutine started by gotest.Go")
		}()
		fn()
		returned = true
	}()

	set := setupwaits.Of(t.Context(), t.testingTB())
	tb := t.testingTB()
	if set != nil {
		tb = set.TB // the suite's: a subtest of BeforeAll ends before the wait
	}
	// A mutex, not a sync.Once: a frame of sync's would be named as the
	// location of the verdict below.
	var mu sync.Mutex
	var waited bool
	wait = func() {
		mu.Lock()
		defer mu.Unlock()
		if waited {
			return
		}
		waited = true
		// Among a method's cleanups only this wait is held to its Timeout.
		if hold := setupwaits.Held(tb); hold != nil {
			defer hold(done)()
		}
		<-done
		if captured != nil {
			panic(captured)
		}
		if !returned {
			goexited(tb)
		}
	}
	switch {
	case set == nil:
		tb.Cleanup(wait)
	case !set.Add(wait):
		wait() // the suite's waits were drained already: nothing else waits for it
	}
	return wait
}

// goexited ends tb after fn left through runtime.Goexit: as the verdict fn
// left on tb, or as a failure that says what happened.
func goexited(tb testing.TB) {
	switch {
	case tb.Failed():
		tb.FailNow()
	case tb.Skipped():
		tb.SkipNow()
	default:
		report(tb, "goroutine started by gotest.Go exited via runtime.Goexit")
		tb.FailNow()
	}
}
