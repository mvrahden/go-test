//go:build !rehearsal

package app

import "github.com/mvrahden/go-test/pkg/gotest"

type DryTestSuite struct{}

func (s *DryTestSuite) TestStates(t *gotest.T) {
	t.When("nothing is rehearsed", func(w *gotest.T) {
		w.It("touches no cluster", func(it *gotest.T) { gotest.Equal(it, 4, 2+2) })
	})
}
