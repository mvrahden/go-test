package exactpaths

import (
	"testing"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type PathsTestSuite struct{}

func (*PathsTestSuite) TestOutcomes(t *gotest.T) {
	t.It("a", func(it *gotest.T) { gotest.Fail(it, "unexpected shorter outcome") })
	t.It("a/b", func(it *gotest.T) { gotest.Equal(it, 1, 1) })
}

func (*PathsTestSuite) TestRows(t *gotest.T) {
	for row, item := range gotest.Each(t, []struct{ Name string }{{"a"}, {"a/b"}}) {
		gotest.Equal(row, "a/b", item.Name)
	}
}

func (*PathsTestSuite) TestNative(t *gotest.T) {
	t.T().Run("outer", func(outer *testing.T) {
		outer.Run("inner", func(inner *testing.T) { gotest.Equal(inner, 1, 1) })
	})
	t.T().Run("opaque", func(_ *testing.T) {})
	t.T().Run("asserting", func(outer *testing.T) {
		gotest.Equal(outer, 1, 1)
		outer.Run("inner", func(inner *testing.T) { gotest.Equal(inner, 1, 1) })
	})
}
