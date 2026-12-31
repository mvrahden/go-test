package audit_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/gotestaudit"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// Sequential: each method rewrites the suite source in the same checkout.
type AuditRuntimeReviewTestSuite struct {
	dir, checkout, cache, source, baseStream, baseRecord string
}

func (s *AuditRuntimeReviewTestSuite) TestIncompatibleStreams(t *gotest.T) {
	s.writeSource(t, reviewRuntimeSource)
	t.When("a base stream was recorded by a different version of gotest", func(w *gotest.T) {
		head := s.saveRun(w)
		w.It("audit explains the runner mismatch and makes no runtime claims", func(it *gotest.T) {
			data, err := os.ReadFile(s.baseStream)
			gotest.NoError(it, err)
			base := filepath.Join(it.TempDir(), "old.jsonl")
			changed := strings.Replace(string(data), `"Manifest":{"Version":"`, `"Manifest":{"Version":"old-`, 1)
			gotest.NoError(it, os.WriteFile(base, []byte(changed), 0o600))
			r := readRuntime(it, s.auditRuntime(it, base, head, "--format=json"))
			gotest.Contains(it, r.Reason, "different gotest versions")
			gotest.Zero(it, r.Compared)
			gotest.Empty(it, r.Rows)
		})
	})
	t.When("only one of the two runs uses short mode", func(w *gotest.T) {
		head := s.saveRun(w, "-short")
		w.It("audit identifies the selection mismatch without claiming a missing case", func(it *gotest.T) {
			r := readRuntime(it, s.auditRuntime(it, s.baseStream, head, "--format=json"))
			gotest.Contains(it, r.Reason, "-short")
			gotest.Zero(it, r.Compared)
			gotest.Empty(it, r.Rows)
		})
	})
	t.When("the streams ran under different build settings", func(w *gotest.T) {
		head := s.saveRun(w, "-tags=reviewcontrol")
		w.It("audit explains the build mismatch and compares no runtime cases", func(it *gotest.T) {
			r := readRuntime(it, s.auditRuntime(it, s.baseStream, head, "--format=json"))
			gotest.Contains(it, r.Reason, "different Go versions or build flags")
			gotest.Zero(it, r.Compared)
			// A second artifact may match the explicit flags while its build
			// environment still differs from the base's.
			artifact := s.saveRun(it)
			data, err := os.ReadFile(artifact)
			gotest.NoError(it, err)
			old, ok := gotestspec.RunOf(readRuntimeEvents(it, data))
			gotest.True(it, ok)
			gotest.NotEmpty(it, old.Manifest.BuildContext)
			changed := strings.Replace(string(data), old.Manifest.BuildContext, strings.Repeat("a", 64), 1)
			gotest.NoError(it, os.WriteFile(artifact, []byte(changed), 0o600))
			r = readRuntime(it, s.auditRuntime(it, s.baseStream, artifact, "--format=json"))
			gotest.Contains(it, r.Reason, "different build environments")
			gotest.Zero(it, r.Compared)
		})
	})
	t.When("one stream repeats its test executions", func(w *gotest.T) {
		head := s.saveRun(w, "-count=2")
		w.It("audit explains the repetition and compares no runtime cases", func(it *gotest.T) {
			r := readRuntime(it, s.auditRuntime(it, s.baseStream, head, "--format=json"))
			gotest.Contains(it, r.Reason, "repeated tests with -count")
			gotest.Zero(it, r.Compared)
		})
	})
	t.When("a legacy stream has no recorded suite scope", func(w *gotest.T) {
		head := s.saveRun(w)
		data, err := os.ReadFile(head)
		gotest.NoError(w, err)
		// Remove only the new scope field, as in a legacy closing event.
		before, closing, _ := strings.Cut(strings.TrimSuffix(string(data), "\n"), `,"Suites":`)
		gotest.NotEmpty(w, closing)
		gotest.NoError(w, os.WriteFile(head, []byte(before+"}}\n"), 0o600))
		w.It("audit explains the unknown scope and reports no runtime row changes", func(it *gotest.T) {
			r := readRuntime(it, s.auditRuntime(it, s.baseStream, head, "--format=json"))
			gotest.Contains(it, r.Reason, "did not record suite scope")
			gotest.Empty(it, r.Rows)
		})
	})
}

func readRuntimeEvents(t *gotest.T, data []byte) []gotestspec.TestEvent {
	events, err := gotestspec.ParseEvents(strings.NewReader(string(data)))
	gotest.NoError(t, err)
	return events
}

const reviewRuntimeSource = `package calc

import "github.com/mvrahden/go-test/pkg/gotest"

type RuntimeTestSuite struct{}

var runtimeRows = []struct{ Desc string }{{"first"}, {"second"}}
var extraCheck = true

func (*RuntimeTestSuite) TestRows(t *gotest.T) {
	for row := range gotest.Each(t, runtimeRows) {
		gotest.Equal(row, 1, Sub(2, 1))
	}
}

func (*RuntimeTestSuite) TestAssertion(t *gotest.T) {
	gotest.Equal(t, 1, Sub(2, 1))
	if extraCheck {
		gotest.Equal(t, 2, Sub(2, 0))
	}
}

func (*RuntimeTestSuite) TestOrigin(t *gotest.T) {
	t.It("still here", func(it *gotest.T) { gotest.Equal(it, 1, Sub(3, 2)) })
	t.It("moving row", func(it *gotest.T) { gotest.Equal(it, 2, Sub(3, 1)) })
}

func (*RuntimeTestSuite) TestDestination(t *gotest.T) {
	t.It("already here", func(it *gotest.T) { gotest.Equal(it, 1, Sub(2, 1)) })
}
`

func (s *AuditRuntimeReviewTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Timeout: 3 * time.Minute, SetupTimeout: time.Minute}
}

func (s *AuditRuntimeReviewTestSuite) BeforeAll(t *gotest.T) {
	dir, err := os.MkdirTemp("", "gotest-audit-runtime-")
	gotest.NoError(t, err)
	s.dir = dir
	s.checkout = gatesCheckout(t, dir, "checkout")
	s.cache = filepath.Join(dir, "cache")
	s.source = filepath.Join(s.checkout, "calc", "runtime_suite_test.go")
	s.baseRecord = filepath.Join(dir, "base.json")
	s.writeSource(t, reviewRuntimeSource)
	git(t, s.checkout, "add", "-A")
	git(t, s.checkout, "-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "commit", "-q", "-m", "runtime cases")
	base := auditIn(t, s.checkout, s.cache, "--record", "--output="+s.baseRecord, "./calc")
	gotest.Equal(t, 0, base.Exit, "stdout: %s\nstderr: %s", base.Stdout, base.Stderr)
	s.baseStream = s.saveRun(t)
}

func (s *AuditRuntimeReviewTestSuite) AfterAll(t *gotest.T) {
	if s.dir != "" {
		gotest.NoError(t, os.RemoveAll(s.dir))
	}
}

func (s *AuditRuntimeReviewTestSuite) writeSource(t *gotest.T, text string) {
	gotest.NoError(t, os.WriteFile(s.source, []byte(text), 0o600))
}

func (s *AuditRuntimeReviewTestSuite) saveRun(t *gotest.T, flags ...string) string {
	file := filepath.Join(t.TempDir(), "run.jsonl")
	args := append([]string{"-json", "./calc"}, flags...)
	run, err := testkit.RunCLIWithEnv(t.Context(), s.checkout, append(outside(s.dir), "GOTEST_CACHE_DIR="+s.cache), args...)
	gotest.NoError(t, err)
	gotest.Equal(t, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
	gotest.NoError(t, os.WriteFile(file, []byte(run.Stdout), 0o600))
	return file
}

func (s *AuditRuntimeReviewTestSuite) auditRuntime(t *gotest.T, baseStream, headStream string, args ...string) testkit.Run {
	flags := []string{"--base-record=" + s.baseRecord, "--evidence=" + headStream}
	if baseStream != "" {
		flags = append(flags, "--base-evidence="+baseStream)
	}
	flags = append(flags, args...)
	flags = append(flags, "./calc")
	out := auditIn(t, s.checkout, s.cache, flags...)
	gotest.Equal(t, 0, out.Exit, "stdout: %s\nstderr: %s", out.Stdout, out.Stderr)
	return out
}

func readRuntime(t *gotest.T, run testkit.Run) *gotestaudit.RuntimeComparison { //nolint:gocritic // hugeParam: a run as RunCLI returns it
	var doc gotestaudit.Document
	gotest.NoError(t, json.Unmarshal([]byte(run.Stdout), &doc))
	gotest.NotZero(t, doc.RuntimeComparison)
	return doc.RuntimeComparison
}

func (s *AuditRuntimeReviewTestSuite) TestRuntimeComparison(t *gotest.T) {
	t.When("matching passing leaves report fewer assertions in the head run without a source body change", func(w *gotest.T) {
		s.writeSource(w, strings.Replace(reviewRuntimeSource, "extraCheck = true", "extraCheck = false", 1))
		head := s.saveRun(w)
		w.It("audit reports the old and new counts without failing the weakening policy", func(it *gotest.T) {
			run := s.auditRuntime(it, s.baseStream, head, "--format=json", "--fail-on=all,changed")
			gotest.Empty(it, readDoc(it, run.Stdout).Behaviors)
			r := readRuntime(it, run)
			gotest.Len(it, r.Declines, 1)
			loss := r.Declines[0]
			gotest.Equal(it, "TestRuntimeTestSuite/TestAssertion", loss.Test)
			gotest.Equal(it, 2, loss.Base)
			gotest.Equal(it, 1, loss.Head)
			gotest.Equal(it, r.BaselinePassed, r.HeadPassed)
		})
	})

	t.When("a passing leaf does not report its assertion count", func(w *gotest.T) {
		s.writeSource(w, reviewRuntimeSource)
		head := s.saveRun(w)
		data, err := os.ReadFile(head)
		gotest.NoError(w, err)
		var kept []string
		for line := range strings.SplitSeq(string(data), "\n") {
			if strings.Contains(line, `"Test":"TestRuntimeTestSuite/TestAssertion"`) && strings.Contains(line, `"Key":"gotest.assertions"`) {
				continue
			}
			kept = append(kept, line)
		}
		gotest.NoError(w, os.WriteFile(head, []byte(strings.Join(kept, "\n")), 0o600))
		w.It("audit explains that the count is missing and reports no decline for that leaf", func(it *gotest.T) {
			r := readRuntime(it, s.auditRuntime(it, s.baseStream, head, "--format=json"))
			gotest.Empty(it, r.Declines)
			i := slices.IndexFunc(r.Unavailable, func(u gotestaudit.RuntimeUnavailable) bool {
				return u.Test == "TestRuntimeTestSuite/TestAssertion"
			})
			gotest.GreaterOrEqual(it, i, 0)
			gotest.Contains(it, r.Unavailable[i].Reason, "did not report an assertion count")
		})
	})

	t.When("a table's second runtime row is replaced by a third while the method still passes", func(w *gotest.T) {
		s.writeSource(w, reviewRuntimeSource)
		shortBase := s.saveRun(w, "-short")
		s.writeSource(w, strings.Replace(reviewRuntimeSource, `{"second"}`, `{"third"}`, 1))
		head := s.saveRun(w, "-short")
		w.It("audit shows the missing and new names together with the method rerun", func(it *gotest.T) {
			r := readRuntime(it, s.auditRuntime(it, shortBase, head, "--format=json"))
			gotest.Len(it, r.Rows, 1)
			row := r.Rows[0]
			gotest.Len(it, row.Missing, 1)
			gotest.Len(it, row.New, 1)
			gotest.Equal(it, "TestRuntimeTestSuite/TestRows/second", row.Missing[0].Test)
			gotest.Equal(it, "TestRuntimeTestSuite/TestRows/third", row.New[0].Test)
			gotest.Contains(it, row.Method.Rerun, "-short")
			gotest.Contains(it, row.Missing[0].Rerun, "-run '^TestRuntimeTestSuite$/^TestRows$'")
			gotest.Equal(it, row.Method.Rerun, row.Missing[0].Rerun)
			for _, format := range []string{"text", "md"} {
				out := s.auditRuntime(it, shortBase, head, "--format="+format)
				gotest.Contains(it, out.Stdout, "Missing row: second")
				gotest.Contains(it, out.Stdout, "New row: third")
				gotest.Contains(it, out.Stdout, "Rerun the method")
			}
		})
	})

	t.When("both runs execute a row whose declaration moved to another method", func(w *gotest.T) {
		line := "\tt.It(\"moving row\", func(it *gotest.T) { gotest.Equal(it, 2, Sub(3, 1)) })\n"
		dest := "\tt.It(\"already here\", func(it *gotest.T) { gotest.Equal(it, 1, Sub(2, 1)) })\n"
		source := strings.Replace(reviewRuntimeSource, line, "", 1)
		s.writeSource(w, strings.Replace(source, dest, dest+line, 1))
		head := s.saveRun(w)
		w.It("audit links its old and new paths to the new declaration", func(it *gotest.T) {
			r := readRuntime(it, s.auditRuntime(it, s.baseStream, head, "--format=json"))
			gotest.Empty(it, r.Rows)
			gotest.Len(it, r.Moves, 1)
			move := r.Moves[0]
			gotest.Equal(it, "TestRuntimeTestSuite/TestOrigin/moving_row", move.Base.Test)
			gotest.Equal(it, "TestRuntimeTestSuite/TestDestination/moving_row", move.Head.Test)
			gotest.NotZero(it, move.Head.Location)
			gotest.Contains(it, move.Head.Location.File, "runtime_suite_test.go")
			md := s.auditRuntime(it, s.baseStream, head, "--format=md")
			gotest.Regexp(it, `runtime_suite_test.go#L[0-9]+`, md.Stdout)
		})
	})

	t.When("the head run selects only the first row of a two-row method", func(w *gotest.T) {
		s.writeSource(w, reviewRuntimeSource)
		head := s.saveRun(w, "-run", "^TestRuntimeTestSuite$/^TestRows$/^first$")
		w.It("audit reports the narrower scope without reporting the unselected row as missing", func(it *gotest.T) {
			r := readRuntime(it, s.auditRuntime(it, s.baseStream, head, "--format=json"))
			gotest.Empty(it, r.Rows)
			gotest.Empty(it, r.Declines)
			gotest.Regexp(it, "filtered|selection", s.auditRuntime(it, s.baseStream, head).Stdout)
		})
	})

	t.When("a head stream is available without a base stream", func(w *gotest.T) {
		s.writeSource(w, strings.Replace(reviewRuntimeSource, "Sub(2, 0)", "Sub(3, 1)", 1))
		head := s.saveRun(w)
		w.It("audit explains the unavailable runtime comparison and still reports source changes", func(it *gotest.T) {
			run := s.auditRuntime(it, "", head, "--format=json")
			gotest.NotEmpty(it, readDoc(it, run.Stdout).Behaviors)
			gotest.Contains(it, readRuntime(it, run).Reason, "no base stream")
		})
	})
}

func (s *AuditRuntimeReviewTestSuite) TestPortableBaseline(t *gotest.T) {
	t.When("a clean checkout exports a passing summary for review", func(w *gotest.T) {
		s.writeSource(w, reviewRuntimeSource)
		w.It("the baseline retains case counts without the stream or invocation and refuses a dirty replacement", func(it *gotest.T) {
			export := func(file string) string {
				run, err := testkit.RunCLIWithEnv(it.Context(), s.checkout, append(outside(s.dir), "GOTEST_CACHE_DIR="+s.cache), "summary", "--save-baseline="+file, "./calc")
				gotest.NoError(it, err)
				gotest.Zero(it, run.Exit, "%s", run.Stderr)
				return run.Stderr
			}
			file := filepath.Join(it.TempDir(), "clean.baseline")
			msg := export(file)
			b, err := gotestrunner.ReadReview(file)
			gotest.NoError(it, err, "%s", msg)
			if b == nil {
				return
			}
			gotest.True(it, slices.ContainsFunc(b.Cases, func(c gotestrunner.ReviewCase) bool { return c.Assertions != nil && *c.Assertions > 0 }))
			data, err := os.ReadFile(file)
			gotest.NoError(it, err)
			for _, secret := range []string{"Output", "--save-baseline", s.checkout, "InputHash", "Args", "Elapsed"} {
				gotest.NotContains(it, string(data), secret)
			}
			s.writeSource(it, reviewRuntimeSource+"\n// uncommitted\n")
			defer s.writeSource(it, reviewRuntimeSource)
			dirty := filepath.Join(it.TempDir(), "dirty.baseline")
			gotest.Contains(it, export(dirty), "baseline unavailable")
			_, err = os.Stat(dirty)
			gotest.True(it, os.IsNotExist(err))
		})
	})
}

func (s *AuditRuntimeReviewTestSuite) TestAutomaticBaseline(t *gotest.T) {
	t.When("a developer reviews an edit after complete base and working tree runs", func(w *gotest.T) {
		s.writeSource(w, reviewRuntimeSource)
		s.saveRun(w)
		s.writeSource(w, strings.Replace(reviewRuntimeSource, "extraCheck = true", "extraCheck = false", 1))
		defer s.writeSource(w, reviewRuntimeSource)
		s.saveRun(w)
		w.It("audit finds the exact local baseline and the measured decline until the source changes again", func(it *gotest.T) {
			audit := func(flags ...string) *gotestaudit.Document {
				run := auditIn(it, s.checkout, s.cache, append([]string{"--base=HEAD", "--format=json", "--fail-on=all,changed", "./calc"}, flags...)...)
				gotest.Zero(it, run.Exit, "%s", run.Stderr)
				var d gotestaudit.Document
				gotest.NoError(it, json.Unmarshal([]byte(run.Stdout), &d))
				return &d
			}
			d := audit()
			gotest.NotZero(it, d.Baseline)
			if d.Baseline == nil {
				return
			}
			gotest.Empty(it, d.Baseline.Reason)
			gotest.Equal(it, "local", d.Baseline.Origin)
			gotest.NotZero(it, d.RuntimeComparison)
			if r := d.RuntimeComparison; r != nil {
				gotest.Len(it, r.Declines, 1)
				gotest.Equal(it, 2, r.Declines[0].Base)
				gotest.Equal(it, 1, r.Declines[0].Head)
			}
			gotest.Empty(it, d.Streams)
			gotest.Zero(it, audit("--baseline=off").Baseline)
			s.writeSource(it, reviewRuntimeSource+"\n// stale\n")
			stale := audit()
			gotest.Contains(it, stale.Baseline.Reason, "inputs changed")
			gotest.Zero(it, stale.RuntimeComparison)
		})
	})
}

func (s *AuditRuntimeReviewTestSuite) TestTextBaseline(t *gotest.T) {
	t.When("a developer runs the suites in text mode before and after removing a dynamic row", func(w *gotest.T) {
		cache := w.TempDir()
		run := func(source string) {
			s.writeSource(w, source)
			r, err := testkit.RunCLIWithEnv(w.Context(), s.checkout, append(outside(s.dir), "GOTEST_CACHE_DIR="+cache, "GOTEST_AGENT=0"), "./calc")
			gotest.NoError(w, err)
			gotest.Zero(w, r.Exit, "%s", r.Stderr)
			gotest.Contains(w, r.Stderr, "gotest: PASS")
		}
		defer s.writeSource(w, reviewRuntimeSource)
		run(reviewRuntimeSource)
		edited := strings.Replace(reviewRuntimeSource, `, {"second"}`, "", 1)
		run(strings.Replace(edited, "extraCheck = true", "extraCheck = false", 1))
		w.It("audit identifies the missing row from local history without a saved event stream", func(it *gotest.T) {
			r := auditIn(it, s.checkout, cache, "--base=HEAD", "--format=json", "--fail-on=all,changed", "./calc")
			gotest.Zero(it, r.Exit, "%s", r.Stderr)
			var d gotestaudit.Document
			gotest.NoError(it, json.Unmarshal([]byte(r.Stdout), &d))
			gotest.Empty(it, d.Streams)
			gotest.NotZero(it, d.RuntimeComparison, "%s", r.Stdout)
			gotest.Len(it, d.RuntimeComparison.Rows, 1)
			row := d.RuntimeComparison.Rows[0]
			gotest.Len(it, row.Missing, 1)
			gotest.Equal(it, []string{"TestRuntimeTestSuite", "TestRows", "second"}, row.Missing[0].Path)
			gotest.Len(it, d.RuntimeComparison.Declines, 1)
			history := filepath.Join(cache, "runs", "*", "history")
			for suffix, want := range map[string]int{".json": 2, ".jsonl.gz": 0, ".baseline": 2} {
				files, err := filepath.Glob(filepath.Join(history, "*"+suffix))
				gotest.NoError(it, err)
				gotest.Len(it, files, want, "%s", suffix)
			}
		})
	})
}

func (*AuditRuntimeReviewTestSuite) TestTextVariants(t *gotest.T) {
	t.When("a package has internal and external suites with the same name and only the external check changes between two ordinary runs", func(w *gotest.T) {
		dir := w.TempDir()
		checkout := gatesCheckout(w, dir, "variants")
		cache := filepath.Join(dir, "cache")
		const internal = `package calc

import "github.com/mvrahden/go-test/pkg/gotest"

type SameTestSuite struct{}
func (*SameTestSuite) TestShared(t *gotest.T) {
 gotest.Equal(t, 1, 1)
 gotest.Equal(t, 2, 2)
}
`
		external := strings.Replace(internal, "package calc", "package calc_test", 1)
		ext := filepath.Join(checkout, "calc", "external_test.go")
		gotest.NoError(w, os.WriteFile(filepath.Join(checkout, "calc", "internal_test.go"), []byte(internal), 0o600))
		gotest.NoError(w, os.WriteFile(ext, []byte(external), 0o600))
		git(w, checkout, "add", "-A")
		git(w, checkout, "-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "commit", "-q", "-m", "suite variants")
		run := func() {
			r, err := testkit.RunCLIWithEnv(w.Context(), checkout, append(outside(dir), "GOTEST_CACHE_DIR="+cache, "GOTEST_AGENT=0"), "./calc")
			gotest.NoError(w, err)
			gotest.Zero(w, r.Exit, "%s", r.Stderr)
		}
		run()
		gotest.NoError(w, os.WriteFile(ext, []byte(strings.Replace(external, "gotest.Equal(t, 2, 2)", "", 1)), 0o600))
		run()
		w.It("the automatic review attributes the decline to the external suite and keeps the internal case distinct", func(it *gotest.T) {
			r := auditIn(it, checkout, cache, "--base=HEAD", "--format=json", "./calc")
			gotest.Zero(it, r.Exit, "%s", r.Stderr)
			var doc gotestaudit.Document
			gotest.NoError(it, json.Unmarshal([]byte(r.Stdout), &doc))
			gotest.NotZero(it, doc.RuntimeComparison, "%s", r.Stdout)
			c := doc.RuntimeComparison
			gotest.Empty(it, c.Reason, "%s", r.Stdout)
			gotest.Len(it, c.Declines, 1, "%s", r.Stdout)
			gotest.True(it, c.Declines[0].External)
			gotest.Equal(it, []string{"TestSameTestSuite", "TestShared#01"}, c.Declines[0].Path)
			gotest.Equal(it, 2, c.Declines[0].Base)
			gotest.Equal(it, 1, c.Declines[0].Head)
		})
	})
}
