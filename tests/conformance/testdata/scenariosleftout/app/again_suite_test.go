//go:build rehearsal

package app

import "github.com/mvrahden/go-test/pkg/gotest"

type AgainTestSuite struct{}

func (s *AgainTestSuite) TestStates(t *gotest.T) {
	t.When("the app starts", func(w *gotest.T) {
		w.It("listens", func(it *gotest.T) { gotest.Equal(it, 4, 2+2) })
	})
}
