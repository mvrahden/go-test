package gotest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mvrahden/go-test/internal/setupwaits"
	"github.com/mvrahden/go-test/pkg/gotest/internal/assert"
)

// NewT wraps a *testing.T, for a helper or a hook written against
// *testing.T that calls code taking a *T.
func NewT(t *testing.T) *T {
	return &T{t: t, tb: t, c: censusOf(t), bubbled: isBubbleT(t)}
}

// T is the test a suite method runs as: assertions report to it, Context
// carries the suite's deadline and stop, and It, When and Each nest
// behaviors below it.
type T struct {
	t   *testing.T
	tb  testing.TB
	ctx context.Context
	// soft makes a failing assertion record its failure and return.
	soft bool
	// c counts the assertions of t's test; nil when it counts none.
	c *census
	// by is the reason AssertsBy declared on a T whose test counts none.
	by *string
	// bubbled marks the T of a Bubble's callback, or one made from it.
	bubbled bool
}

// T returns the underlying *testing.T. It is nil when a suite hook runs under
// a Benchmark* or Fuzz* method, where the wrapper's own testing type stands in;
// the generator rejects a hook that calls T() in such a suite. It is also nil
// inside Eventually and Consistently.
func (t *T) T() *testing.T {
	if countsFile != nil {
		if c := t.census(); c != nil {
			// A group that also hands out its testing.T may have raw
			// subtests mixed in with the children gotest can count.
			c.exposed.Store(true)
		}
	}
	return t.t
}

func (t *T) testingTB() testing.TB {
	if t.t != nil {
		return t.t
	}
	return t.tb
}

// Context is the test's context. It ends at the suite's Timeout, at a stop
// and when the test ends. In BeforeAll the SetupTimeout bounds it while
// BeforeAll runs; once BeforeAll returned it has no deadline and ends when
// the methods are done, before AfterAll.
func (t *T) Context() context.Context {
	t.refuseInBubble("Context")
	if t.ctx != nil {
		return t.ctx
	}
	return t.testingTB().Context()
}

// NewTWithDeadline wraps t with a context that expires after timeout, so a test
// can hold work to a tighter budget than the suite's own. The context is derived
// from t.Context() and is released when the test ends: for a *gotest.T that is
// the suite's context, its deadline and stop included; for a *testing.T it is
// the testing package's, which carries neither. [Go] on the result is waited
// for where it would be on t.
func NewTWithDeadline[TB *testing.T | *T](t TB, timeout time.Duration) *T {
	var base *T
	switch v := any(t).(type) {
	case *T:
		base = v
	case *testing.T:
		base = NewT(v)
	}
	ctx, cancel := context.WithTimeout(base.Context(), timeout)
	base.testingTB().Cleanup(cancel)
	return &T{t: base.t, tb: base.tb, ctx: ctx, soft: base.soft, c: base.census(), by: base.by, bubbled: base.bubbled}
}

// NewTWithContext wraps t, overriding what [T.Context] reports. Use it when the
// context cannot be expressed as a deadline off t.Context() — injected values,
// or a lifetime that has to differ from the test's own.
//
// The caller owns the context; nothing here cancels it. A *testing.B or
// *testing.F yields a T with no *testing.T behind it: T() returns nil, and
// It, When and Each panic.
func NewTWithContext(tb testing.TB, ctx context.Context) *T {
	t, _ := tb.(*testing.T)
	return &T{t: t, tb: tb, ctx: ctx, c: censusOf(t), bubbled: isBubbleT(t)}
}

// Errorf fails the test at the caller's line and goes on.
func (t *T) Errorf(format string, args ...any) {
	report(t.testingTB(), fmt.Sprintf(format, args...))
}

// report fails tb with msg at the user's line: gotest's own frames are
// marked as helpers, and msg's leading location is dropped when it names
// that same line.
func report(tb testing.TB, msg string) {
	if goFrame := assert.SkipInternalFrames(tb); goFrame != "" {
		msg = strings.TrimPrefix(msg, goFrame+": ")
	}
	tb.Errorf("%s", msg)
}

// FailNow ends the test now, as failed.
func (t *T) FailNow() {
	t.testingTB().FailNow()
}

// Skipf skips the test at the caller's line, with the formatted reason.
func (t *T) Skipf(format string, args ...any) {
	assert.SkipInternalFrames(t.testingTB())
	t.testingTB().Skipf(format, args...)
}

// Setenv sets the environment variable key to value and restores it when the
// test ends.
func (t *T) Setenv(key, value string) {
	t.testingTB().Setenv(key, value)
}

// TempDir returns a new temporary directory, removed when the test ends.
func (t *T) TempDir() string {
	return t.testingTB().TempDir()
}

// Name returns the test's name as testing gave it; in a hook under a benchmark
// or fuzz target, the wrapper's.
func (t *T) Name() string {
	return t.testingTB().Name()
}

//go:noinline
func execTestFn(testFn func(it *T), it *T) { testFn(it) }

// sub builds the *T for a nested behavior. A nested subtest gets its own context
// from the testing package, which carries none of the parent's deadline — so a
// suite's configured Timeout would silently stop applying the moment a test
// entered a When or an It. Deriving from the parent keeps its deadline and
// values, and registering the cancel on the child ends it with the child.
//
// A T without a context of its own may still be BeforeAll's, wrapped around a
// hook's *testing.T: the child then carries the suite's [Go] waits.
func (t *T) sub(tt *testing.T) *T {
	if t.ctx == nil {
		if set := setupwaits.Of(context.Background(), t.testingTB()); set != nil {
			return NewTWithContext(tt, setupwaits.With(tt.Context(), set))
		}
		return NewT(tt)
	}
	ctx, cancel := context.WithCancel(t.ctx)
	tt.Cleanup(cancel)
	return NewTWithContext(tt, ctx)
}

// It runs testFn as a subtest named by description, the outcome a behavior
// promises. A When and its Its are what gotest spec renders and what a
// scenario in specs/ is bound to. It panics on a T that has no *testing.T.
func (t *T) It(description string, testFn func(it *T)) {
	if t.t == nil {
		panic("gotest: It/When are unavailable in benchmark/fuzz lifecycle hooks")
	}
	t.refuseInBubble("It")
	if t.refuseBubbled("It") {
		return
	}
	t.opens()
	by := t.declared()
	t.t.Run(description, func(tt *testing.T) {
		if !selectedOutcome(tt) {
			return
		}
		openCensus(tt, by)
		execTestFn(testFn, t.sub(tt))
	})
}

// When runs fn as a subtest named by description, the condition the Its
// inside it hold under. A When and its Its are what gotest spec renders and
// what a scenario in specs/ is bound to. It panics on a T that has no
// *testing.T.
func (t *T) When(description string, fn func(w *T)) {
	if t.t == nil {
		panic("gotest: It/When are unavailable in benchmark/fuzz lifecycle hooks")
	}
	t.refuseInBubble("When")
	if t.refuseBubbled("When") {
		return
	}
	t.opens()
	by := t.declared()
	t.t.Run(description, func(tt *testing.T) {
		openCensus(tt, by)
		execTestFn(fn, t.sub(tt))
	})
}
