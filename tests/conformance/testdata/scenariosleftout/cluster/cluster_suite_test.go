//go:build rehearsal

package cluster

import "github.com/mvrahden/go-test/pkg/gotest"

type ClusterTestSuite struct{}

func (s *ClusterTestSuite) TestStates(t *gotest.T) {
	t.When("a node is drained", func(w *gotest.T) {
		w.It("moves its pods", func(it *gotest.T) { gotest.Fail(it, "a left-out test ran") })
	})
}
