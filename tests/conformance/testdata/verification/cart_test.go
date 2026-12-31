package verification

import (
	"testing"

	"github.com/mvrahden/go-test/pkg/gotest"
)

func (*CartTestSuite) TestRaw(t *gotest.T) {
	t.T().Run("raw", func(inner *testing.T) { gotest.Equal(inner, 1, 1) })
}

type CartTestSuite struct{}

func (*CartTestSuite) TestAdd(t *gotest.T) {
	t.When("one item", func(w *gotest.T) {
		w.It("quantity", func(it *gotest.T) { gotest.Equal(it, 1, 1) })
		w.It("price", func(it *gotest.T) { gotest.Equal(it, 2, 2) })
	})
}
