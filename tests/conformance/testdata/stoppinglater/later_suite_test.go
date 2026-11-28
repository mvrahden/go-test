// Package stoppinglater holds one suite of a later group: a run stopped
// while the default group runs never starts it.
package stoppinglater

import "github.com/mvrahden/go-test/pkg/gotest"

type LaterTestSuite struct{}

func (s *LaterTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{ExclusiveGroup: "later"}
}

func (s *LaterTestSuite) TestRuns(t *gotest.T) { gotest.True(t, true) }
