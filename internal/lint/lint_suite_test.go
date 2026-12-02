package lint_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/lint"
	"github.com/mvrahden/go-test/pkg/gotest"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/packages"
)

// byAnalysistest is what a test that hands T() to analysistest declares:
// analysistest fails it on a diagnostic its fixture does not declare.
const byAnalysistest = "analysistest, given T(), fails it on a diagnostic its fixture does not declare"

// LintTestSuite tests the gotest lint analyzer rules and nolint directive parsing.
type LintTestSuite struct{}

func (s *LintTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 6 * time.Minute}
}

// analysistest type-checks the fixture package and everything it imports, which
// dwarfs the analysis itself: a package loaded on its own measured ~2.2s against
// ~0.2s marginal once batched into a shared load. So the rules are grouped by
// call, not split by rule.
//
// Two calls because a call has one mode. Checking fixes over the whole set would
// demand a .golden for every broad fixture, tying sample's expected rewrite to
// the fix output of every rule that fires in it.

// diagnosticFixtures are the packages whose want comments are the whole
// expectation; none of them records a suggested fix.
var diagnosticFixtures = []string{
	"sample",
	"withtestify",
	"withtestifysuite",
	"withnolint",
	"withnolintreason",
	"withforeign",
	"withpollscope",
	"withcleanup",
	"withdirectcalls",
	"withnolint_file",
	"withsharedfixture",
	"withalias",
	"bench",
	"benchhelper",
	"fuzz",
}

// rewriteFixtures are the packages that additionally pin the rewrite a rule
// offers, each against its own .golden.
var rewriteFixtures = []string{
	"withsimplify",
	"withsimplifyverdicts",
	"withsimplifytypes",
	"withfailguard",
	"withfailguard_noimport",
	"withredundant",
	"withtescape",
	"withwording",
	"withnodeadline",
}

func (s *LintTestSuite) TestDiagnostics(t *gotest.T) {
	t.When("every rule's fixture package", func(w *gotest.T) {
		w.It("reports exactly the diagnostics its want comments declare", func(it *gotest.T) {
			it.AssertsBy(byAnalysistest)
			analysistest.Run(it.T(), analysistest.TestData(), lint.Analyzer, diagnosticFixtures...)
		})
	})
}

func (s *LintTestSuite) TestSuggestedFixes(t *gotest.T) {
	t.When("a rule that offers a rewrite", func(w *gotest.T) {
		w.It("produces the fix recorded in the golden file", func(it *gotest.T) {
			it.AssertsBy(byAnalysistest)
			analysistest.RunWithSuggestedFixes(it.T(), analysistest.TestData(), lint.Analyzer, rewriteFixtures...)
		})
	})
}

// A golden is the source a fix leaves behind, so it must type-check: a fix
// whose output does not compile is source damage whatever the diagnostics
// say, and analysistest only compares text.
func (s *LintTestSuite) TestGoldenFilesTypeCheck(t *gotest.T) {
	// One load for all of them: what they import is type-checked once.
	errs := goldenTypeErrors(analysistest.TestData(), rewriteFixtures...)
	t.When("a rewrite fixture's golden files stand in for its sources", func(w *gotest.T) {
		for _, fixture := range rewriteFixtures {
			w.It("type-checks "+fixture, func(it *gotest.T) {
				gotest.Empty(it, errs[fixture])
			})
		}
	})
}

// goldenTypeErrors loads the fixtures the way analysistest does (GOPATH mode
// over testdata), in one load, with every .go file overlaid by its .golden,
// and returns per fixture the errors of its package and its test variants. A
// fixture without a golden is reported as an error, since there is nothing to
// check.
func goldenTypeErrors(testdata string, fixtures ...string) map[string][]string {
	errs := map[string][]string{}
	overlay := map[string][]byte{}
	var patterns []string
	for _, fixture := range fixtures {
		goldens := gotest.Must(filepath.Glob(filepath.Join(testdata, "src", fixture, "*.golden")))
		if len(goldens) == 0 {
			errs[fixture] = []string{"no golden in " + fixture}
			continue
		}
		for _, golden := range goldens {
			overlay[strings.TrimSuffix(golden, ".golden")] = gotest.Must(os.ReadFile(golden))
		}
		patterns = append(patterns, fixture)
	}
	if len(patterns) == 0 {
		return errs
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports |
			packages.NeedDeps | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo,
		Dir:     filepath.Join(testdata, "src"),
		Env:     append(os.Environ(), "GOPATH="+testdata, "GO111MODULE=off", "GOPROXY=off"),
		Tests:   true,
		Overlay: overlay,
	}
	for _, pkg := range gotest.Must(packages.Load(cfg, patterns...)) {
		// A test variant is "<fixture>_test" or "<fixture>.test".
		fixture := pkg.PkgPath
		if !slices.Contains(patterns, fixture) {
			fixture = strings.TrimSuffix(strings.TrimSuffix(fixture, "_test"), ".test")
		}
		if !slices.Contains(patterns, fixture) {
			errs[fixture] = append(errs[fixture], "loaded "+pkg.ID+", which no fixture names")
			continue
		}
		for _, err := range pkg.Errors {
			errs[fixture] = append(errs[fixture], err.Error())
		}
	}
	return errs
}

func (s *LintTestSuite) TestDisableNolintFlag(t *gotest.T) {
	t.When("analyzer flags", func(w *gotest.T) {
		w.It("registers the disable-nolint flag", func(it *gotest.T) {
			f := lint.Analyzer.Flags.Lookup("disable-nolint")
			gotest.NotZero(it, f)
			gotest.Equal(it, "false", f.DefValue)
		})
	})
}

func (s *LintTestSuite) TestTierPolicy(t *gotest.T) {
	t.When("tier-derived skip surface", func(w *gotest.T) {
		w.It("registers a skip flag for every non-integrity rule and none for integrity rules", func(it *gotest.T) {
			for _, rule := range []lint.Rule{
				lint.StdlibTest, lint.Testify, lint.AssertionSimplify, lint.AssertionRedundant, lint.FailGuard, lint.TEscape,
				lint.BenchFixtureIO, lint.BenchWait, lint.ConfigNoDeadline,
				lint.FuzzNoOracle, lint.FuzzSeed, lint.FuzzHookIO, lint.FuzzRawSeed,
			} {
				gotest.NotZero(it, lint.Analyzer.Flags.Lookup("skip-"+string(rule)), "missing skip flag for %s", rule)
				gotest.True(it, lint.SkippableRules[rule], "rule %s should be skippable", rule)
			}
			for _, rule := range []lint.Rule{
				lint.Focus, lint.PollScope, lint.TestSignature, lint.SuiteLifecycle,
				lint.BenchLoop, lint.FuzzDeterminism, lint.FuzzStructCorpus, lint.SharedFixtureUndeclared,
				lint.DroppedCase,
			} {
				gotest.Zero(it, lint.Analyzer.Flags.Lookup("skip-"+string(rule)), "unexpected skip flag for %s", rule)
				gotest.False(it, lint.SkippableRules[rule], "integrity rule %s must not be skippable", rule)
			}
			gotest.True(it, lint.Known(lint.Focus))
			gotest.False(it, lint.Known(lint.Rule("nope")))
		})
	})
}

func (s *LintTestSuite) TestParseNolint(t *gotest.T) {
	tests := []struct {
		desc      string
		text      string
		wantOk    bool
		wantRules map[lint.Rule]bool
	}{
		{"blanket nolint", "//nolint", true, nil},
		{"blanket nolint with space", "// nolint", true, nil},
		{"spaced nolint with rule", "// nolint:stdlib-test", true, map[lint.Rule]bool{lint.StdlibTest: true}},
		{"single rule", "//nolint:stdlib-test", true, map[lint.Rule]bool{lint.StdlibTest: true}},
		{"multiple rules", "//nolint:stdlib-test,testify", true, map[lint.Rule]bool{lint.StdlibTest: true, lint.Testify: true}},
		{"with trailing comment", "//nolint:stdlib-test // legacy test", true, map[lint.Rule]bool{lint.StdlibTest: true}},
		{"empty rules", "//nolint:", true, nil},
		{"regular comment", "// some comment", false, nil},
		{"nolint-like", "//nolinting is fun", false, nil},
		{"focus rule", "//nolint:focus", true, map[lint.Rule]bool{lint.Focus: true}},
		{"blanket nolint with reason", "//nolint // legacy test", true, nil},
		{"nolint all", "//nolint:all", true, nil},
		{"nolint all beside a rule", "//nolint:focus,all // why", true, nil},
		{"nolint followed by words", "//nolint because", false, nil},
	}

	for _, tc := range tests {
		t.When(tc.desc, func(w *gotest.T) {
			w.It("parses correctly", func(it *gotest.T) {
				rules, ok := lint.ExportParseNolint(tc.text)
				gotest.Equal(it, tc.wantOk, ok)
				if !ok {
					return
				}
				if tc.wantRules == nil {
					gotest.Empty(it, rules)
				} else {
					gotest.Len(it, tc.wantRules, len(rules))
					for r := range tc.wantRules {
						gotest.True(it, rules[r])
					}
				}
			})
		})
	}
}

func (s *LintTestSuite) TestNolintReason(t *gotest.T) {
	tests := []struct {
		desc, text, want string
	}{
		{"a rule and a reason", "//nolint:stdlib-test // legacy test", "legacy test"},
		{"a bare comment and a reason", "//nolint // legacy test", "legacy test"},
		{"a spaced comment and a reason", "// nolint:focus //  why  ", "why"},
		{"a reason holding slashes", "//nolint:focus // a // b", "a // b"},
		{"no reason", "//nolint:stdlib-test", ""},
		{"an empty reason", "//nolint:stdlib-test //", ""},
		{"slashes without a space before them", "//nolint:focus// why", ""},
	}
	for _, tc := range tests {
		t.When(tc.desc, func(w *gotest.T) {
			w.It("reads the reason after the rules", func(it *gotest.T) {
				gotest.Equal(it, tc.want, lint.ExportNolintReason(tc.text))
			})
		})
	}
}

// SkippedStyleTestSuite runs separately and non-parallel because it
// temporarily mutates the shared analyzer flags.
type SkippedStyleTestSuite struct{}

func (s *SkippedStyleTestSuite) BeforeEach(_ *gotest.T) { lint.ExportSetSkip(lint.FailGuard, true) }
func (s *SkippedStyleTestSuite) AfterEach(_ *gotest.T)  { lint.ExportSetSkip(lint.FailGuard, false) }

func (s *SkippedStyleTestSuite) TestSkipSilencesExpressivenessRule(t *gotest.T) {
	testdata := analysistest.TestData()

	t.When("skip-fail-guard is set", func(w *gotest.T) {
		w.It("reports nothing for fail-guard findings", func(it *gotest.T) {
			it.AssertsBy(byAnalysistest)
			analysistest.Run(it.T(), testdata, lint.Analyzer, "withskippedstyle")
		})
	})
}

// SkippedEscapeTestSuite runs separately and non-parallel because it
// temporarily mutates the shared analyzer flags.
type SkippedEscapeTestSuite struct{}

func (s *SkippedEscapeTestSuite) BeforeEach(_ *gotest.T) { lint.ExportSetSkip(lint.TEscape, true) }
func (s *SkippedEscapeTestSuite) AfterEach(_ *gotest.T)  { lint.ExportSetSkip(lint.TEscape, false) }

func (s *SkippedEscapeTestSuite) TestSkippedRuleReleasesClaims(t *gotest.T) {
	testdata := analysistest.TestData()

	t.When("skip-t-escape is set", func(w *gotest.T) {
		w.It("lets fail-guard take over escaped halting guards", func(it *gotest.T) {
			it.AssertsBy(byAnalysistest)
			analysistest.Run(it.T(), testdata, lint.Analyzer, "withskippedtescape")
		})
	})
}

// DisableNolintTestSuite runs separately and non-parallel because it
// temporarily mutates the shared analyzer flags.
type DisableNolintTestSuite struct{}

func (s *DisableNolintTestSuite) BeforeEach(_ *gotest.T) { lint.ExportSetDisableNolint(true) }
func (s *DisableNolintTestSuite) AfterEach(_ *gotest.T)  { lint.ExportSetDisableNolint(false) }

func (s *DisableNolintTestSuite) TestNolintDirectivesIgnored(t *gotest.T) {
	testdata := analysistest.TestData()

	t.When("disable-nolint is set", func(w *gotest.T) {
		w.It("reports all diagnostics regardless of nolint directives", func(it *gotest.T) {
			it.AssertsBy(byAnalysistest)
			analysistest.Run(it.T(), testdata, lint.Analyzer, "withdisablednolint")
		})
	})
}

// NolintAllowTestSuite runs separately and non-parallel because it
// temporarily mutates the shared analyzer flags.
type NolintAllowTestSuite struct{}

func (s *NolintAllowTestSuite) BeforeEach(_ *gotest.T) { lint.ExportSetNolintAllow("nilaway") }
func (s *NolintAllowTestSuite) AfterEach(_ *gotest.T)  { lint.ExportSetNolintAllow("") }

func (s *NolintAllowTestSuite) TestListedLinters(t *gotest.T) {
	t.When("nolint-allow lists a linter", func(w *gotest.T) {
		w.It("a nolint comment naming it is no finding, and one naming another still is", func(it *gotest.T) {
			it.AssertsBy(byAnalysistest)
			analysistest.Run(it.T(), analysistest.TestData(), lint.Analyzer, "withnolintallow")
		})
	})
}
