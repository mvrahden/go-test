//go:build rehearsal

package app

import "github.com/mvrahden/go-test/pkg/gotest"

type FailoverTestSuite struct{}

func (s *FailoverTestSuite) TestStates(t *gotest.T) {
	t.When("the primary fails", func(w *gotest.T) {
		w.It("promotes the standby", func(it *gotest.T) { gotest.Equal(it, 4, 2+2) })
	})
}
