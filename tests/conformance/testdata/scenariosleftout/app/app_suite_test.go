package app

import "github.com/mvrahden/go-test/pkg/gotest"

type AppTestSuite struct{}

func (s *AppTestSuite) TestStates(t *gotest.T) {
	t.When("the app starts", func(w *gotest.T) {
		w.It("listens", func(it *gotest.T) { gotest.Equal(it, 4, 2+2) })
	})
}
