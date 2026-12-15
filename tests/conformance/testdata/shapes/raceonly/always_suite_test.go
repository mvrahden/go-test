package raceonly

import "github.com/mvrahden/go-test/pkg/gotest"

// AlwaysTestSuite is built in every build.
type AlwaysTestSuite struct{}

func (s *AlwaysTestSuite) TestRuns(t *gotest.T) { gotest.True(t, true) }
