package behaviorcountfuzz_test

import "github.com/mvrahden/go-test/pkg/gotest"

// FuzzCountTestSuite holds a test beside two fuzz targets: one replays three
// seeds and a corpus file through an It that passes, the other three seeds,
// two failing. Each target is one behavior: 2 passed, 1 failed.
type FuzzCountTestSuite struct{}

func (s *FuzzCountTestSuite) TestPasses(t *gotest.T) { gotest.True(t, true) }

func (s *FuzzCountTestSuite) FuzzPasses(f *gotest.F) {
	f.Add("a")
	f.Add("b")
	f.Add("c")
	f.Fuzz(func(t *gotest.T, in string) {
		t.It("holds one rune", func(it *gotest.T) { gotest.Len(it, in, 1) })
	})
}

func (s *FuzzCountTestSuite) FuzzTwoFail(f *gotest.F) {
	f.Add("ok")
	f.Add("bad")
	f.Add("worse")
	f.Fuzz(func(t *gotest.T, in string) { gotest.Equal(t, "ok", in) })
}
