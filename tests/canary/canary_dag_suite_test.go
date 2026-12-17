package canary_test //nolint:fail-guard // ring 0: raw checks only, never a gotest assertion

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CanaryDagTestSuite runs the shared fixtures' dependency graph: start and
// release order, the release bound, and what a setup's processes see.
// Sequential: each method spawns a full pipeline run of shared fixtures.
type CanaryDagTestSuite struct{ canary }

func (s *CanaryDagTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Timeout: 90 * time.Second, SetupTimeout: 30 * time.Second}
}

func (s *CanaryDagTestSuite) BeforeAll(t *gotest.T) { s.open(t) }

func (s *CanaryDagTestSuite) AfterAll(t *gotest.T) {}

// before reports whether markers holds a and, later, b.
func before(markers []string, a, b string) bool {
	i, j := slices.Index(markers, a), slices.Index(markers, b)
	return i >= 0 && j > i
}

// Shared fixtures started together come up each after what it depends on,
// and are released concurrently, each after the fixtures depending on it.
func (s *CanaryDagTestSuite) TestSharedFixturesStartAndReleaseInDependencyOrder(t *gotest.T) {
	dir := s.check(t, "dagrelease").dir
	markers, _ := testkit.ReadMarkers(filepath.Join(dir, testkit.MarkersFile))
	if !before(markers, "a.BeforeAll ends", "child.BeforeAll begins") {
		t.Errorf("dagrelease: a fixture started before its dependency was up: markers %v", markers)
	}
	if !before(markers, "child.AfterAll ends", "a.AfterAll begins") {
		t.Errorf("dagrelease: a dependent was released after its dependency: markers %v", markers)
	}
	if !before(markers, "b.AfterAll begins", "child.AfterAll ends") || !before(markers, "child.AfterAll begins", "b.AfterAll ends") {
		t.Errorf("dagrelease: independent fixtures were not released together: markers %v", markers)
	}
}

// Under GOTEST_TIMEOUT_SCALE=0.1, with a 100s fixture released at the barrier
// and A (20s), Child (30s, on A) and B (20s) resident, a release that never
// returns is force-killed after 3s plus the longest chain still resident: 8s.
func (s *CanaryDagTestSuite) TestTheTeardownBudgetIsTheLongestResidentChain(t *gotest.T) {
	r := s.runWith(t, "dagrelease", t.TempDir(), []string{"GOTEST_TIMEOUT_SCALE=0.1", "DAGRELEASE_HANG=1"}, testkit.SetupAllowance)
	if r.code != 1 {
		t.Errorf("dagbudget: exit code %d, want 1", r.code)
	}
	if !strings.Contains(r.stderr, "force-killed after 8s;") {
		t.Errorf("dagbudget: the hung release was not force-killed after 8s:\n%s", r.stderr)
	}
}
