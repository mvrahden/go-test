//go:build race

package raceonly

import "github.com/mvrahden/go-test/pkg/gotest"

// RacedTestSuite is built only with the race detector.
type RacedTestSuite struct{}

func (s *RacedTestSuite) TestRuns(t *gotest.T) { gotest.True(t, true) }
