package scenarios_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ScenariosEvidenceTestSuite: a saved stream or a run of its own judges
// each bound scenario.
type ScenariosEvidenceTestSuite struct {
	dir             string
	stream, verify  testkit.Run
	input, verified document
}

const checkoutSpec = "specs/checkout/spec.md"

func (s *ScenariosEvidenceTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second, SetupTimeout: 90 * time.Second}
}

func (s *ScenariosEvidenceTestSuite) BeforeAll(t *gotest.T) {
	s.dir = tempDir(t, "gotest-scenarios-evidence-")
	mod := stage(t, s.dir, "mod")
	events, err := testkit.RunCLI(t.Context(), mod, "-json", "./...")
	gotest.NoError(t, err)
	file := filepath.Join(s.dir, "events.json")
	gotest.NoError(t, os.WriteFile(file, []byte(events.Stdout), 0o600))
	s.stream = scenarios(t, mod, "--input="+file, "--format=json")
	s.input = readDoc(t, &s.stream)
	s.verify = scenarios(t, mod, "--verify", "--format=json")
	s.verified = readDoc(t, &s.verify)
}

func (s *ScenariosEvidenceTestSuite) AfterAll(t *gotest.T) {
	if s.dir != "" {
		gotest.NoError(t, os.RemoveAll(s.dir))
	}
}

func (s *ScenariosEvidenceTestSuite) TestEvidence(t *gotest.T) {
	t.When("scenarios is given a saved stream with --input", func(w *gotest.T) {
		w.It("lists each bound scenario as verified, failing, not-run or vacuous as its behaviors ran", func(it *gotest.T) {
			gotest.Equal(it, "input", s.input.Evidence)
			gotest.Equal(it, map[string]string{
				"A paid order":           "verified",
				"A failed payment":       "failing",
				"A gateway that is down": "not-run",
				"A bank that is offline": "not-run",
				"A receipt":              "vacuous",
				"Parcels":                "failing",
			}, statuses(&s.input, checkoutSpec))
			gotest.Equal(it, "verified", byTitle(it, &s.input, cartSpec, "An empty cart").Status)
		})
		w.It("names the stream's run, its version and arguments and the packages it ran, as the run judged", func(it *gotest.T) {
			gotest.NotZero(it, s.input.Run)
			gotest.NotEmpty(it, s.input.Run.Version)
			gotest.Equal(it, []string{"-json", "./..."}, s.input.Run.Args)
			gotest.Equal(it, []string{"scenmod/checkout", "scenmod/other", "scenmod/shop"}, s.input.Run.Packages)
		})
	})

	t.When("a clause's behavior was skipped or its suite's guard kept it from running", func(w *gotest.T) {
		w.It("lists the scenario as not-run, not verified", func(it *gotest.T) {
			for _, title := range []string{"A gateway that is down", "A bank that is offline"} {
				sc := byTitle(it, &s.input, checkoutSpec, title)
				gotest.Equal(it, "not-run", sc.Status, title)
				gotest.Equal(it, "not-run", sc.Clauses[0].Status, title)
			}
		})
	})

	t.When("scenarios is given --verify", func(w *gotest.T) {
		w.It("runs the packages that hold a bound behavior and no other, and judges the scenarios by that run", func(it *gotest.T) {
			gotest.Equal(it, "run", s.verified.Evidence)
			gotest.NotZero(it, s.verified.Run)
			gotest.Equal(it, []string{"scenmod/checkout", "scenmod/shop"}, s.verified.Run.Packages)
			gotest.Equal(it, statuses(&s.input, checkoutSpec), statuses(&s.verified, checkoutSpec))
			gotest.Equal(it, "failing", byTitle(it, &s.verified, checkoutSpec, "A failed payment").Status)
		})
	})
}

func (s *ScenariosEvidenceTestSuite) TestRows(t *gotest.T) {
	t.When("a bound group sits under the rows of an Each table", func(w *gotest.T) {
		w.It("binds each clause to one behavior, every row's run counting toward its verdict", func(it *gotest.T) {
			sizes := byTitle(it, &s.input, cartSpec, "Sizes")
			gotest.Equal(it, "verified", sizes.Status)
			gotest.Equal(it, []string{"shop/cart_suite_test.go:66"}, at(sizes.Clauses[0].Its))
			parcels := byTitle(it, &s.input, checkoutSpec, "Parcels")
			gotest.Equal(it, "failing", parcels.Status)
			gotest.Equal(it, []string{"checkout/checkout_suite_test.go:41"}, at(parcels.Clauses[0].Its))
		})
	})
}

// ScenariosFreshTestSuite: --check-fresh tells a scenario whose tests changed
// since the saved run stale.
type ScenariosFreshTestSuite struct {
	dir, hashless             string
	fresh, unchecked, noHash  document
	freshRun, policy, noInput testkit.Run
}

const ordersSpec = "specs/orders/spec.md"

func (s *ScenariosFreshTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second, SetupTimeout: 90 * time.Second}
}

func (s *ScenariosFreshTestSuite) BeforeAll(t *gotest.T) {
	s.dir = tempDir(t, "gotest-scenarios-fresh-")
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	mod := filepath.Join(s.dir, "mod")
	gotest.NoError(t, testkit.StageModule(root, filepath.Join("..", "testdata", "scenariosrun"), mod))
	events, err := testkit.RunCLI(t.Context(), mod, "-json", "./...")
	gotest.NoError(t, err)
	gotest.Equal(t, 0, events.Exit, "stderr: %s", events.Stderr)
	file := filepath.Join(s.dir, "events.json")
	gotest.NoError(t, os.WriteFile(file, []byte(events.Stdout), 0o600))
	s.hashless = withoutHashes(t, events.Stdout)
	noHashFile := filepath.Join(s.dir, "hashless.json")
	gotest.NoError(t, os.WriteFile(noHashFile, []byte(s.hashless), 0o600))

	test := filepath.Join(mod, "orders", "orders_suite_test.go")
	src, err := os.ReadFile(test)
	gotest.NoError(t, err)
	gotest.Contains(t, string(src), "gotest.Equal(it, 4, 2+2)")
	gotest.NoError(t, os.WriteFile(test, []byte(strings.Replace(string(src), "gotest.Equal(it, 4, 2+2)", "gotest.Equal(it, 4, 3+1)", 1)), 0o600))

	s.freshRun = scenarios(t, mod, "--input="+file, "--check-fresh", "--format=json")
	s.fresh = readDoc(t, &s.freshRun)
	unchecked := scenarios(t, mod, "--input="+file, "--format=json")
	s.unchecked = readDoc(t, &unchecked)
	noHash := scenarios(t, mod, "--input="+noHashFile, "--check-fresh", "--format=json")
	s.noHash = readDoc(t, &noHash)
	s.policy = scenarios(t, mod, "--input="+file, "--check-fresh", "--fail-on=stale")
	s.noInput = scenarios(t, mod, "--check-fresh")
}

func (s *ScenariosFreshTestSuite) AfterAll(t *gotest.T) {
	if s.dir != "" {
		gotest.NoError(t, os.RemoveAll(s.dir))
	}
}

// withoutHashes is a stream with the input hash dropped from every event.
func withoutHashes(t *gotest.T, stream string) string {
	var b strings.Builder
	for line := range strings.Lines(stream) {
		var ev map[string]any
		if json.Unmarshal([]byte(line), &ev) != nil {
			b.WriteString(line)
			continue
		}
		delete(ev, protocol.InputHashField)
		out, err := json.Marshal(ev)
		gotest.NoError(t, err)
		b.Write(out)
		b.WriteByte('\n')
	}
	return b.String()
}

func (s *ScenariosFreshTestSuite) TestEvidenceOlderThanTheTree(t *gotest.T) {
	t.When("a bound behavior's file changes after the saved run and scenarios judges that stream with --check-fresh", func(w *gotest.T) {
		w.It("lists the scenario as stale, its clauses as the run judged them", func(it *gotest.T) {
			gotest.Equal(it, 0, s.freshRun.Exit, "stderr: %s", s.freshRun.Stderr)
			sc := byTitle(it, &s.fresh, ordersSpec, "An order placed")
			gotest.Equal(it, "stale", sc.Status)
			gotest.Len(it, sc.Clauses, 2)
			for _, c := range sc.Clauses {
				gotest.Equal(it, "verified", c.Status, c.Text)
			}
			gotest.Equal(it, map[string]int{"stale": 1}, s.fresh.Summary.Statuses)
		})
	})

	t.When("a bound behavior's file changes after the saved run and scenarios judges that stream without --check-fresh", func(w *gotest.T) {
		w.It("lists the scenario as the run judged it", func(it *gotest.T) {
			gotest.Equal(it, "verified", byTitle(it, &s.unchecked, ordersSpec, "An order placed").Status)
			gotest.Equal(it, map[string]int{"verified": 1}, s.unchecked.Summary.Statuses)
		})
	})

	t.When("scenarios judges with --check-fresh a stream whose packages carry no input hash", func(w *gotest.T) {
		w.It("lists each scenario as the run judged it and none as stale", func(it *gotest.T) {
			gotest.NotContains(it, s.hashless, `"`+protocol.InputHashField+`"`)
			gotest.Equal(it, "verified", byTitle(it, &s.noHash, ordersSpec, "An order placed").Status)
			gotest.Equal(it, map[string]int{"verified": 1}, s.noHash.Summary.Statuses)
		})
	})

	t.When("--check-fresh is given without --input", func(w *gotest.T) {
		w.It("refuses it with exit 2, naming --input", func(it *gotest.T) {
			gotest.Equal(it, 2, s.noInput.Exit)
			gotest.Empty(it, s.noInput.Stdout)
			gotest.Contains(it, s.noInput.Stderr, "--check-fresh")
			gotest.Contains(it, s.noInput.Stderr, "requires --input")
		})
	})
}

func (s *ScenariosFreshTestSuite) TestAPolicyOnStale(t *gotest.T) {
	t.When("--fail-on=stale is given with --input and --check-fresh and a scenario is stale", func(w *gotest.T) {
		w.It("exits 1", func(it *gotest.T) {
			gotest.Equal(it, 1, s.policy.Exit, "stderr: %s", s.policy.Stderr)
			gotest.Contains(it, s.policy.Stdout, "stale      specs/orders/spec.md:")
			gotest.Contains(it, s.policy.Stdout, "             stale: inputs changed since the run\n")
			lines := strings.Split(strings.TrimSuffix(s.policy.Stdout, "\n"), "\n")
			gotest.Equal(it, "gotest scenarios: FAIL exit 1 | scenarios: 1 (1 stale) | evidence: input | fail-on: stale", lines[len(lines)-1])
		})
	})
}
