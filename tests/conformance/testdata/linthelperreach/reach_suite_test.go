package linthelperreach

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
	"github.com/mvrahden/go-test/tests/conformance/testdata/linthelperreach/helpers"
)

type CleanupTestSuite struct{}

func (s *CleanupTestSuite) TestImported(t *gotest.T) { helpers.RegisterCleanup(t) }

func (s *CleanupTestSuite) TestQuiet(t *gotest.T) { helpers.QuietCleanup(t) }

func (s *CleanupTestSuite) TestTB(t *gotest.T) { cleanupTB(t.T()) }

func cleanupTB(tb testing.TB) { tb.Cleanup(func() {}) }

// Four chains of twelve helpers each: one reached in fewer rounds than its
// length would be found on some runs and missed on others.
type ChainTestSuite struct{}

func (s *ChainTestSuite) TestChainA(t *gotest.T) { a1(t.T()) }

func (s *ChainTestSuite) TestChainB(t *gotest.T) { b1(t.T()) }

func (s *ChainTestSuite) TestChainC(t *gotest.T) { c1(t.T()) }

func (s *ChainTestSuite) TestChainD(t *gotest.T) { d1(t.T()) }

func a1(t *testing.T) { a2(t) }

func a2(t *testing.T) { a3(t) }

func a3(t *testing.T) { a4(t) }

func a4(t *testing.T) { a5(t) }

func a5(t *testing.T) { a6(t) }

func a6(t *testing.T) { a7(t) }

func a7(t *testing.T) { a8(t) }

func a8(t *testing.T) { a9(t) }

func a9(t *testing.T) { a10(t) }

func a10(t *testing.T) { a11(t) }

func a11(t *testing.T) { a12(t) }

func a12(t *testing.T) { t.Cleanup(func() {}) }

func b1(t *testing.T) { b2(t) }

func b2(t *testing.T) { b3(t) }

func b3(t *testing.T) { b4(t) }

func b4(t *testing.T) { b5(t) }

func b5(t *testing.T) { b6(t) }

func b6(t *testing.T) { b7(t) }

func b7(t *testing.T) { b8(t) }

func b8(t *testing.T) { b9(t) }

func b9(t *testing.T) { b10(t) }

func b10(t *testing.T) { b11(t) }

func b11(t *testing.T) { b12(t) }

func b12(t *testing.T) { t.Cleanup(func() {}) }

func c1(t *testing.T) { c2(t) }

func c2(t *testing.T) { c3(t) }

func c3(t *testing.T) { c4(t) }

func c4(t *testing.T) { c5(t) }

func c5(t *testing.T) { c6(t) }

func c6(t *testing.T) { c7(t) }

func c7(t *testing.T) { c8(t) }

func c8(t *testing.T) { c9(t) }

func c9(t *testing.T) { c10(t) }

func c10(t *testing.T) { c11(t) }

func c11(t *testing.T) { c12(t) }

func c12(t *testing.T) { t.Cleanup(func() {}) }

func d1(t *testing.T) { d2(t) }

func d2(t *testing.T) { d3(t) }

func d3(t *testing.T) { d4(t) }

func d4(t *testing.T) { d5(t) }

func d5(t *testing.T) { d6(t) }

func d6(t *testing.T) { d7(t) }

func d7(t *testing.T) { d8(t) }

func d8(t *testing.T) { d9(t) }

func d9(t *testing.T) { d10(t) }

func d10(t *testing.T) { d11(t) }

func d11(t *testing.T) { d12(t) }

func d12(t *testing.T) { t.Cleanup(func() {}) }

type FuzzHelpersTestSuite struct{}

func (s *FuzzHelpersTestSuite) FuzzLocal(f *gotest.F) {
	addSeeds(f)
	f.Fuzz(func(t *gotest.T, in string) { assertRoundTrip(t, in) })
}

func (s *FuzzHelpersTestSuite) FuzzImported(f *gotest.F) {
	helpers.AddSeeds(f)
	f.Fuzz(func(t *gotest.T, in string) { helpers.AssertRoundTrip(t, in) })
}

func (s *FuzzHelpersTestSuite) FuzzNoAssert(f *gotest.F) {
	f.Add("seed")
	f.Fuzz(func(t *gotest.T, in string) { describe(t, in) })
}

func (s *FuzzHelpersTestSuite) FuzzClock(f *gotest.F) {
	f.Add("seed")
	f.Fuzz(func(t *gotest.T, in string) {
		_ = stamp()
		_ = helpers.Stamp()
		gotest.Equal(t, in, in)
	})
}

func (s *FuzzHelpersTestSuite) FuzzFuncValue(f *gotest.F) {
	f.Add("seed")
	f.Fuzz(func(t *gotest.T, in string) { verify(t, in) })
}

// verify is a function value: lint cannot read which body it holds.
var verify = func(t *gotest.T, in string) { gotest.Equal(t, in, in) }

func addSeeds(f *gotest.F) { f.Add("seed") }

func assertRoundTrip(t *gotest.T, in string) { gotest.Equal(t, in, in) }

func describe(t *gotest.T, in string) { _, _ = t, in }

func stamp() int64 { return stampNow() }

func stampNow() int64 { return time.Now().UnixNano() }

type HookIOTestSuite struct{}

func (s *HookIOTestSuite) BeforeEach(t *gotest.T) { prepare() }

func (s *HookIOTestSuite) FuzzInput(f *gotest.F) {
	f.Add("seed")
	f.Fuzz(func(t *gotest.T, in string) { gotest.Equal(t, in, in) })
}

func prepare() { openInput() }

func openInput() { _, _ = os.Open("input.json") }

type BenchHelpersTestSuite struct {
	Store *StoreFixture
}

func (s *BenchHelpersTestSuite) BenchmarkLoop(b *gotest.B) {
	for b.Loop() {
		settle()
		s.lookup()
		work()
		background()
	}
}

func (s *BenchHelpersTestSuite) BenchmarkImported(b *gotest.B) { helpers.Setup(b) }

func (s *BenchHelpersTestSuite) lookup() { _ = s.Store }

func settle() { time.Sleep(time.Millisecond) }

type HookTestSuite struct {
	DB *DBFixture
}

func (s *HookTestSuite) TestReset(t *gotest.T) { reset(s.DB) }

func reset(db *DBFixture) { _ = db.BeforeEach(context.Background()) }

type SharedTestSuite struct{}

func (s *SharedTestSuite) TestRead(t *gotest.T) { readCache() }

func readCache() { _ = cache }

// TestInIt hands an It callback's T to the helper.
func (s *CleanupTestSuite) TestInIt(t *gotest.T) {
	t.It("registers", func(it *gotest.T) { helpers.RegisterCleanup(it) })
}
