package conventions_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/speccatalog"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// DrillCatalogTestSuite pins tests/drill/README.md to tests/drill/mutants:
// every patch is listed, every listed name has a patch, and every patch
// names the check that must catch it and what runs to judge it. A mutant the
// README does not mention is a guard nobody knows exists; a row without a
// patch guards nothing.
type DrillCatalogTestSuite struct {
	reading speccatalog.Reading
}

// SuiteConfig: Parallel, as its methods only read. Setup builds the CLI and
// runs it twice at once: just over 30s on a cold Windows.
func (s *DrillCatalogTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, SetupTimeout: 45 * time.Second}
}

// BeforeAll reads the conformance suites as the drill's planner does.
func (s *DrillCatalogTestSuite) BeforeAll(t *gotest.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	gotest.NoError(t, err)
	s.reading, err = speccatalog.Read(t.Context(), root)
	gotest.NoError(t, err)
}

func (s *DrillCatalogTestSuite) AfterAll(t *gotest.T) {}

// catalogRowRe matches a table row whose first cell is a backticked mutant name.
var catalogRowRe = regexp.MustCompile("(?m)^\\| `([a-z0-9-]+)` \\|")

func (s *DrillCatalogTestSuite) TestEveryMutantIsCatalogued(t *gotest.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	gotest.NoError(t, err)
	drill := filepath.Join(root, "tests", "drill")

	patchFiles, err := filepath.Glob(filepath.Join(drill, "mutants", "*.patch"))
	gotest.NoError(t, err)
	gotest.NotEmpty(t, patchFiles)
	var patches []string
	for _, f := range patchFiles {
		patches = append(patches, strings.TrimSuffix(filepath.Base(f), ".patch"))
	}

	readme, err := os.ReadFile(filepath.Join(drill, "README.md"))
	gotest.NoError(t, err)
	var listed []string
	for _, m := range catalogRowRe.FindAllStringSubmatch(string(readme), -1) {
		listed = append(listed, m[1])
	}

	t.When("the mutant directory and the README table are compared", func(w *gotest.T) {
		w.It("lists exactly the patches that exist", func(it *gotest.T) {
			gotest.ElementsMatch(it, patches, listed)
		})
	})

	t.When("each patch is read", func(w *gotest.T) {
		w.It("names the check that must catch it on an Expect: line", func(it *gotest.T) {
			for _, f := range patchFiles {
				data, err := os.ReadFile(f)
				gotest.NoError(it, err)
				gotest.Regexp(it, "(?m)^Expect: .+", string(data), "%s has no Expect: line", filepath.Base(f))
			}
		})
		w.It("is judged by runs naming only clauses the specs state and tests their packages declare", func(it *gotest.T) {
			specs, err := speccatalog.LoadSpecs(root)
			gotest.NoError(it, err)
			index := &speccatalog.SuiteIndex{Root: root}
			for _, f := range patchFiles {
				data, err := os.ReadFile(f)
				gotest.NoError(it, err)
				runs, problems := speccatalog.JudgeRuns(specs, &s.reading, data)
				for _, r := range runs {
					_, declared, err := r.AloneIn(index)
					gotest.NoError(it, err)
					problems = append(problems, declared...)
				}
				gotest.Empty(it, problems, "%s", filepath.Base(f))
			}
		})
	})
}

// CI schedules the drill shards from tests/drill/timings.json; a key whose
// patch was renamed or removed would weigh nothing and hide the rename.
func (s *DrillCatalogTestSuite) TestTimingsNameOnlyExistingMutants(t *gotest.T) {
	drill, err := filepath.Abs(filepath.Join("..", "..", "tests", "drill"))
	gotest.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(drill, "timings.json"))
	gotest.NoError(t, err)
	var timings map[string]float64
	gotest.NoError(t, json.Unmarshal(data, &timings))
	gotest.NotEmpty(t, timings)
	for name, seconds := range timings {
		_, err := os.Stat(filepath.Join(drill, "mutants", name+".patch"))
		gotest.NoError(t, err, "timings.json names %s, which has no patch", name)
		gotest.Greater(t, seconds, 0.0, "timings.json gives %s no positive seconds", name)
	}
}
