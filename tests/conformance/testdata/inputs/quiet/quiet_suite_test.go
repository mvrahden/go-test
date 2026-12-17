package quiet_test

import "github.com/mvrahden/go-test/pkg/gotest"

type QuietTestSuite struct{}

func (s *QuietTestSuite) TestReadsNothing(t *gotest.T) { gotest.Equal(t, 1, 1) }
