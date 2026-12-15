package benchhelper

import (
	"testing"

	"benchhelper/loops"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// runN loops on the stdlib B the benchmark's escape hands it.
func runN(tb *testing.B) {
	for i := 0; i < tb.N; i++ {
		_ = i
	}
}

// setup neither loops nor hands b on.
func setup(b *gotest.B) { b.ReportAllocs() }

// run is a function value: lint cannot read which body it holds.
var run = func(b *gotest.B) {
	for b.Loop() {
	}
}

// outer and inner hand b on to the loop two calls down.
func outer(b *gotest.B) { inner(b) }

func inner(b *gotest.B) { runN(b.B()) }

// check asserts on b, through a helper too, and never loops.
func check(b *gotest.B) { setup(b) }

type ReachTestSuite struct{}

func (s *ReachTestSuite) loop(b *gotest.B) {
	for b.Loop() {
	}
}

func (s *ReachTestSuite) BenchmarkEscape(b *gotest.B) { runN(b.B()) }

func (s *ReachTestSuite) BenchmarkMethod(b *gotest.B) { s.loop(b) }

func (s *ReachTestSuite) BenchmarkOtherPackage(b *gotest.B) { loops.Run(b, func() {}) }

func (s *ReachTestSuite) BenchmarkFuncValue(b *gotest.B) { run(b) }

func (s *ReachTestSuite) BenchmarkOnlyAsserts(b *gotest.B) { // want `benchmark ReachTestSuite\.BenchmarkOnlyAsserts never calls b\.Loop\(\) — nothing is measured`
	gotest.True(b, true)
}

func (s *ReachTestSuite) BenchmarkSetupOnly(b *gotest.B) { // want `benchmark ReachTestSuite\.BenchmarkSetupOnly never calls b\.Loop\(\) — nothing is measured`
	setup(b)
}

func (s *ReachTestSuite) BenchmarkDeepChain(b *gotest.B) { outer(b) }

func (s *ReachTestSuite) BenchmarkDeepNoLoop(b *gotest.B) { // want `benchmark ReachTestSuite\.BenchmarkDeepNoLoop never calls b\.Loop\(\) — nothing is measured`
	check(b)
}
