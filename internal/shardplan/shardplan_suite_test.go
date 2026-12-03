package shardplan_test

import (
	"github.com/mvrahden/go-test/internal/shardplan"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type AssignTestSuite struct{}

func (s *AssignTestSuite) SuiteConfig() gotest.SuiteConfig { return gotest.SuiteConfig{Parallel: true} }

func (s *AssignTestSuite) TestBalancesByWeight(t *gotest.T) {
	got := shardplan.Assign([]string{"d", "c", "b", "a"}, map[string]float64{"a": 10, "b": 6, "c": 5, "d": 1}, 2)
	gotest.Equal(t, [][]string{{"a", "d"}, {"b", "c"}}, got)
}

func (s *AssignTestSuite) TestAnUnknownPackageWeighsTheMedian(t *gotest.T) {
	got := shardplan.Assign([]string{"a", "b", "c", "x"}, map[string]float64{"a": 10, "b": 2, "c": 4, "gone": 99}, 2)
	gotest.Equal(t, [][]string{{"a"}, {"b", "c", "x"}}, got)
}

func (s *AssignTestSuite) TestInputOrderDoesNotMatter(t *gotest.T) {
	w := map[string]float64{"a": 3, "b": 3, "c": 2}
	gotest.Equal(t, shardplan.Assign([]string{"a", "b", "c"}, w, 2), shardplan.Assign([]string{"c", "b", "a", "a"}, w, 2))
}

func (s *AssignTestSuite) TestMoreShardsThanPackages(t *gotest.T) {
	gotest.Equal(t, [][]string{{"a"}, {}, {}}, shardplan.Assign([]string{"a"}, nil, 3))
}
