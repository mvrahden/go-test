package audit_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/gotestaudit"
	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type AuditHelperReviewTestSuite struct {
	dir      string
	checkout string
	baseRun  string
}

func (s *AuditHelperReviewTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: time.Minute, SetupTimeout: time.Minute}
}

const helperSource = `package helperreview

import "github.com/mvrahden/go-test/pkg/gotest"

func checkShape(t *gotest.T) {
	gotest.NoError(t, nil)
	gotest.Equal(t, 0, 0)
	gotest.True(t, true)
}
`

func (s *AuditHelperReviewTestSuite) BeforeAll(t *gotest.T) {
	dir, err := os.MkdirTemp("", "gotest-helper-review-")
	gotest.NoError(t, err)
	s.dir = dir
	s.checkout = filepath.Join(dir, "checkout")
	gotest.NoError(t, os.Mkdir(s.checkout, 0o750))
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	gotest.NoError(t, testkit.WriteModule(root, s.checkout, "helperreview"))
	writeHelperFixture(t, s.checkout, "helpers_test.go", helperSource)
	var suite strings.Builder
	suite.WriteString(`package helperreview

import "github.com/mvrahden/go-test/pkg/gotest"

type ShapeTestSuite struct{}

func (s *ShapeTestSuite) TestShape(t *gotest.T) {
	t.When("running a command", func(w *gotest.T) {
`)
	for i := range 101 {
		checks := "gotest.True(it, true)"
		switch {
		case i < 4:
			checks = "checkShape(it); checkShape(it)"
		case i < 52:
			checks = "checkShape(it)"
		}
		fmt.Fprintf(&suite, "\t\tw.It(\"case %02d\", func(it *gotest.T) { %s })\n", i, checks)
	}
	suite.WriteString("\t})\n}\n")
	writeHelperFixture(t, s.checkout, "shapes_suite_test.go", suite.String())
	git(t, s.checkout, "init", "-q")
	git(t, s.checkout, "add", "-A")
	git(t, s.checkout, "-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "commit", "-q", "-m", "baseline")
	s.baseRun = s.capture(t, s.checkout, dir, "base")
}

func (s *AuditHelperReviewTestSuite) AfterAll(t *gotest.T) {
	if s.dir != "" {
		gotest.NoError(t, os.RemoveAll(s.dir))
	}
}

func writeHelperFixture(t *gotest.T, dir, name, source string) {
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600))
}

func (s *AuditHelperReviewTestSuite) capture(t *gotest.T, checkout, artifacts, name string) string {
	run, err := testkit.RunCLIWithEnv(t.Context(), checkout, outside(s.dir), "-json", ".")
	gotest.NoError(t, err)
	gotest.Equal(t, 0, run.Exit, "stderr: %s", run.Stderr)
	writeHelperFixture(t, artifacts, name+".jsonl", run.Stdout)
	return filepath.Join(artifacts, name+".jsonl")
}

func (s *AuditHelperReviewTestSuite) edited(t *gotest.T, source string) string {
	checkout := filepath.Join(t.TempDir(), "checkout")
	git(t, s.dir, "clone", "-q", s.checkout, checkout)
	writeHelperFixture(t, checkout, "helpers_test.go", source)
	return checkout
}

func (s *AuditHelperReviewTestSuite) audit(t *gotest.T, checkout string, args ...string) *testkit.Run {
	run, err := testkit.RunCLIWithEnv(t.Context(), checkout, outside(s.dir), append([]string{"audit", "--base=HEAD"}, args...)...)
	gotest.NoError(t, err)
	gotest.Equal(t, 0, run.Exit, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
	return &run
}

func helperReviewDoc(t *gotest.T, run *testkit.Run) gotestaudit.Document {
	var doc gotestaudit.Document
	gotest.NoError(t, json.Unmarshal([]byte(run.Stdout), &doc))
	return doc
}

func (s *AuditHelperReviewTestSuite) TestSharedHelper(t *gotest.T) {
	var doc gotestaudit.Document
	var checkout string
	var headRun string
	t.When("a comparison finds one check removed from a helper used by 52 of 101 passing behaviors", func(w *gotest.T) {
		checkout = s.edited(w, strings.Replace(helperSource, "\tgotest.Equal(t, 0, 0)\n", "", 1))
		headRun = s.capture(w, checkout, w.TempDir(), "head")
		doc = helperReviewDoc(w, s.audit(w, checkout, "--format=json", "--base-evidence="+s.baseRun, "--evidence="+headRun, "--fail-on=all,changed,failing,not-run,vacuous,stale"))
		w.It("shows one helper review with the removed line and all 52 possible callers", func(it *gotest.T) {
			gotest.Len(it, doc.HelperReviews, 1)
			review := doc.HelperReviews[0]
			gotest.Equal(it, "checkShape", review.Helper)
			gotest.Equal(it, "helpers_test.go", review.Head.File)
			gotest.Equal(it, 5, review.Head.Line)
			gotest.Contains(it, review.Diff, "@@ -5,5 +5,4 @@")
			gotest.Contains(it, review.Diff, "-\tgotest.Equal(t, 0, 0)")
			gotest.Len(it, review.PossibleCallers, 52)
			gotest.Equal(it, "TestShapeTestSuite/TestShape/running_a_command/case_00", review.PossibleCallers[0].Test)
		})
		w.It("groups the 52 measured assertion declines into that review and leaves the policy exit unchanged", func(it *gotest.T) {
			gotest.Len(it, doc.HelperReviews, 1)
			review := doc.HelperReviews[0]
			gotest.Len(it, review.MeasuredLosses, 52)
			gotest.NotZero(it, doc.RuntimeComparison)
			runtime := doc.RuntimeComparison
			gotest.Empty(it, runtime.Reason)
			gotest.Equal(it, 101, runtime.BaselinePassed)
			gotest.Equal(it, 101, runtime.HeadPassed)
			gotest.Len(it, runtime.Declines, 52)
			gotest.NotZero(it, doc.Review)
			gotest.Contains(it, doc.Review.Changes, "52 cases with fewer assertions")
			gotest.Contains(it, doc.Review.Rerun, strings.TrimPrefix(runtime.Declines[0].Rerun, "go tool gotest"))
			var lost int
			for i := range runtime.Declines {
				decline := &runtime.Declines[i]
				gotest.Equal(it, decline.Selector, review.MeasuredLosses[i])
				gotest.Equal(it, review.ID, decline.HelperReview)
				lost += decline.Base - decline.Head
			}
			gotest.Equal(it, 56, lost)
			gotest.Empty(it, doc.Findings)
			text := s.audit(it, checkout, "--base-evidence="+s.baseRun, "--evidence="+headRun, "--fail-on=all,changed,failing,not-run,vacuous,stale")
			gotest.Contains(it, text.Stdout, "52 possible callers, 52 measured assertion declines")
			gotest.Contains(it, text.Stdout, "assertions 6 → 4")
			gotest.NotContains(it, text.Stdout, "case_51")
			md := s.audit(it, checkout, "--format=md", "--base-evidence="+s.baseRun, "--evidence="+headRun)
			gotest.Contains(it, md.Stdout, "<summary>Possible callers and measured declines</summary>")
			gotest.Contains(it, md.Stdout, `case\_51`)
		})
	})
	t.When("a helper replaces an assertion with another and the behaviors run the same number of assertions", func(w *gotest.T) {
		w.It("shows the helper diff for review without a measured assertion decline", func(it *gotest.T) {
			checkout := s.edited(it, strings.Replace(helperSource, "gotest.Equal(t, 0, 0)", "gotest.GreaterOrEqual(t, 0, 0)", 1))
			run := s.capture(it, checkout, it.TempDir(), "equal")
			d := helperReviewDoc(it, s.audit(it, checkout, "--format=json", "--base-evidence="+s.baseRun, "--evidence="+run))
			gotest.Len(it, d.HelperReviews, 1)
			gotest.Contains(it, d.HelperReviews[0].Diff, "+\tgotest.GreaterOrEqual(t, 0, 0)")
			gotest.Empty(it, d.HelperReviews[0].MeasuredLosses)
			gotest.NotZero(it, d.RuntimeComparison)
			gotest.Empty(it, d.RuntimeComparison.Reason)
			gotest.Equal(it, 101, d.RuntimeComparison.Compared)
			gotest.Empty(it, d.RuntimeComparison.Declines)
		})
	})
	t.When("the head only changes spacing and comments in a helper", func(w *gotest.T) {
		w.It("lists no helper review", func(it *gotest.T) {
			checkout := s.edited(it, strings.Replace(helperSource, "\tgotest.Equal(t, 0, 0)", "\n\t// Compare the command's exit.\n\tgotest.Equal(t,0,0)", 1))
			d := helperReviewDoc(it, s.audit(it, checkout, "--format=json"))
			gotest.Empty(it, d.HelperReviews)
			gotest.Empty(it, d.Findings)
		})
	})
}

const variantHelperFixture = `package PACKAGE

import "github.com/mvrahden/go-test/pkg/gotest"

type VariantTestSuite struct{}

func (s *VariantTestSuite) TestShape(t *gotest.T) {
	s.check(t)
}

func (s *VariantTestSuite) TestIndirect(t *gotest.T) {
	check := checkValue[int]
	check(t, 1)
}

func (s *VariantTestSuite) check(t *gotest.T) {
	checkValue(t, 1)
}

func checkValue[T comparable](t *gotest.T, value T) {
	gotest.Equal(t, value, value)
}
`

const baseOnlyHelperCaller = `
func (s *VariantTestSuite) TestRemoved(t *gotest.T) {
	s.check(t)
}
`

func (s *AuditHelperReviewTestSuite) TestHelperVariants(t *gotest.T) {
	t.When("a local method passes its test handle to a changed helper and two test variants declare the same test path", func(w *gotest.T) {
		w.It("names the transitive caller in its own variant without attributing the other variant's caller", func(it *gotest.T) {
			checkout := filepath.Join(it.TempDir(), "checkout")
			gotest.NoError(it, os.Mkdir(checkout, 0o750))
			root, err := testkit.RepoRoot()
			gotest.NoError(it, err)
			gotest.NoError(it, testkit.WriteModule(root, checkout, "helperreview"))
			internal := strings.Replace(variantHelperFixture, "PACKAGE", "helperreview", 1)
			internal = strings.Replace(internal, "gotest.Equal(t, value, value)", "gotest.NoError(t, nil)", 1)
			external := strings.Replace(variantHelperFixture, "PACKAGE", "helperreview_test", 1)
			writeHelperFixture(it, checkout, "internal_suite_test.go", internal)
			writeHelperFixture(it, checkout, "external_suite_test.go", external+baseOnlyHelperCaller)
			git(it, checkout, "init", "-q")
			git(it, checkout, "add", "-A")
			git(it, checkout, "-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "commit", "-q", "-m", "variants")
			writeHelperFixture(it, checkout, "external_suite_test.go", strings.Replace(external, "gotest.Equal(t, value, value)", "gotest.Same(t, &value, &value)", 1))
			d := helperReviewDoc(it, s.audit(it, checkout, "--format=json"))
			gotest.Len(it, d.HelperReviews, 1)
			review := d.HelperReviews[0]
			gotest.True(it, review.External)
			gotest.Equal(it, "checkValue", review.Helper)
			gotest.Equal(it, "external_suite_test.go", review.Base.File)
			gotest.Len(it, review.PossibleCallers, 2)
			gotest.Equal(it, "TestVariantTestSuite/TestRemoved", review.PossibleCallers[0].Test)
			gotest.True(it, review.PossibleCallers[0].BaseOnly)
			gotest.NotZero(it, review.RunnableCaller())
			gotest.Equal(it, "TestVariantTestSuite/TestShape", review.RunnableCaller().Test)
			gotest.Equal(it, "external_suite_test.go", review.RunnableCaller().File)
		})
	})
}

func (s *AuditHelperReviewTestSuite) TestAutomaticHelperReview(t *gotest.T) {
	t.When("the same shared helper edit is reviewed from run history and a portable baseline", func(w *gotest.T) {
		checkout := s.edited(w, helperSource)
		work := w.TempDir()
		count := filepath.Join(work, "executions")
		baseline := filepath.Join(work, "review.baseline")
		head := filepath.Join(work, "head.jsonl")
		writeHelperFixture(w, checkout, "execution_test.go", `package helperreview
import "os"
func init() {
 f,err:=os.OpenFile(os.Getenv("REVIEW_EXECUTIONS"),os.O_CREATE|os.O_APPEND|os.O_WRONLY,0600)
 if err!=nil {panic(err)}
 defer f.Close()
 if _,err=f.WriteString("run\n");err!=nil {panic(err)}
}
`)
		git(w, checkout, "add", "-A")
		git(w, checkout, "-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "commit", "-qm", "track suite execution")
		ref := strings.TrimSpace(git(w, checkout, "rev-parse", "HEAD"))
		run := func(t *gotest.T, cache string, args ...string) *testkit.Run {
			env := append(outside(s.dir), "GOTEST_CACHE_DIR="+filepath.Join(work, cache), "REVIEW_EXECUTIONS="+count)
			result, err := testkit.RunCLIWithEnv(t.Context(), checkout, env, args...)
			gotest.NoError(t, err)
			gotest.Zero(t, result.Exit, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
			return &result
		}
		run(w, "local", "summary", "--save-baseline="+baseline, ".")
		writeHelperFixture(w, checkout, "helpers_test.go", strings.Replace(helperSource, "\tgotest.Equal(t, 0, 0)\n", "", 1))
		git(w, checkout, "-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "commit", "-qam", "remove a helper assertion")
		run(w, "local", "summary", "--events-file="+head, ".")
		w.It("both reviews link the same measured losses without executing tests again", func(it *gotest.T) {
			args := []string{"audit", "--base=" + ref, "--format=json", "--fail-on=all,changed", "."}
			bytes, err := os.ReadFile(count)
			gotest.NoError(it, err)
			gotest.NotEmpty(it, bytes)
			local := helperReviewDoc(it, run(it, "local", args...))
			args[3] = "--fail-on=all,changed,failing,not-run,vacuous,stale"
			remote := helperReviewDoc(it, run(it, "other", append(args, "--baseline="+baseline, "--evidence="+head)...))
			args[3] = "--fail-on=all,changed"
			for _, doc := range []*gotestaudit.Document{&local, &remote} {
				gotest.NotZero(it, doc.Baseline)
				gotest.Empty(it, doc.Baseline.Reason)
				gotest.Equal(it, ref, doc.Baseline.Commit)
				gotest.Len(it, doc.HelperReviews, 1)
				gotest.Len(it, doc.HelperReviews[0].MeasuredLosses, 52)
				gotest.Equal(it, 101, doc.RuntimeComparison.Compared)
				gotest.Len(it, doc.RuntimeComparison.Declines, 52)
			}
			gotest.Equal(it, local.RuntimeComparison.Declines, remote.RuntimeComparison.Declines)
			gotest.Empty(it, local.Streams)
			gotest.Len(it, remote.Streams, 1)
			gotest.NoError(it, os.WriteFile(baseline, []byte("{"), 0o600))
			broken := helperReviewDoc(it, run(it, "local", append(args, "--baseline="+baseline)...))
			gotest.NotEmpty(it, broken.Baseline.Reason)
			gotest.Zero(it, broken.RuntimeComparison)
			gotest.Len(it, broken.HelperReviews, 1)
			after, err := os.ReadFile(count)
			gotest.NoError(it, err)
			gotest.Equal(it, string(bytes), string(after))
		})
	})
}
