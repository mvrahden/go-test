//go:build torn

package torn

import "github.com/mvrahden/go-test/pkg/gotest"

type TornTestSuite struct{}

func (s *TornTestSuite) TestStates(t *gotest.T) {
	t.When("a file is torn", func(w *gotest.T) {
		w.It("cannot be read", func(it *gotest.T) { gotest.Equal(it, 4, missing) })
	})
}
