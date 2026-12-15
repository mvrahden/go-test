//go:build rehearsal && netbsd

package app

import "github.com/mvrahden/go-test/pkg/gotest"

type PortTestSuite struct{}

func (s *PortTestSuite) TestStates(t *gotest.T) {
	t.When("the host is a NetBSD", func(w *gotest.T) {
		w.It("starts there", func(it *gotest.T) { gotest.Equal(it, 4, 2+2) })
	})
}
