package audit_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type AuditReviewTestSuite struct{}

func (s *AuditReviewTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: time.Minute}
}

func (s *AuditReviewTestSuite) TestTheReview(t *gotest.T) {
	t.When("audit compares a changed clause with an unavailable base stream", func(w *gotest.T) {
		tmp := w.TempDir()
		dir := gatesCheckout(w, tmp, "repo%20")
		cache := filepath.Join(tmp, "cache")
		src := filepath.Join(dir, "calc", "review_suite_test.go")
		const start = `package calc
import "github.com/mvrahden/go-test/pkg/gotest"

type AmountTestSuite struct{}
func (*AmountTestSuite) TestAmount(t *gotest.T) {
	t.When("a fee applies", func(w *gotest.T) {
		w.It("charges once", func(it *gotest.T) {
			gotest.Equal(it, 1, Sub(3, 2))
`
		const end = `		})
	})
}
`
		gotest.NoError(w, os.WriteFile(src, []byte(start+"gotest.Equal(it, 2, Sub(3, 1))\n"+end), 0o600))
		base := filepath.Join(tmp, "base.json")
		gotest.Equal(w, 0, record(w, dir, base).Exit)
		gotest.NoError(w, os.WriteFile(src, []byte(start+end), 0o600))
		spec := filepath.Join(dir, "specs", "fees", "spec.md")
		gotest.NoError(w, os.MkdirAll(filepath.Dir(spec), 0o700))
		gotest.NoError(w, os.WriteFile(spec, []byte(`## Requirements
### Requirement: Fees
#### Scenario: Charge one fee
- **WHEN** a fee applies
- **THEN** charges once
#### Scenario: Another fee
- **WHEN** a second fee applies
- **THEN** charges once
`), 0o600))
		args := []string{"--base-record=" + base, "--base-evidence=" + filepath.Join(tmp, "expired.jsonl")}
		w.It("keeps the source finding and points to the clause's scenario and exact rerun while explaining the missing evidence", func(it *gotest.T) {
			run := auditIn(it, dir, cache, append(args, "--format=json")...)
			gotest.Equal(it, 0, run.Exit, run.Stderr)
			var doc struct {
				Review struct {
					Checks, Changes, Evidence, Next, Rerun string
					Scenarios                              []struct {
						File, Title string
						Line        int
					}
				}
			}
			gotest.NoError(it, json.Unmarshal([]byte(run.Stdout), &doc))
			gotest.Contains(it, run.Stdout, `"class":"assertions"`)
			r := doc.Review
			gotest.Contains(it, r.Checks, "source")
			gotest.Contains(it, r.Changes, "1 weakening")
			gotest.Contains(it, r.Evidence, "base stream unreadable")
			gotest.Contains(it, r.Next, "assertions")
			gotest.Contains(it, r.Rerun, "-run '^TestAmountTestSuite$/^TestAmount$/^a_fee_applies$/^charges_once$' gatesmod/calc")
			gotest.Len(it, r.Scenarios, 1)
			gotest.Equal(it, "specs/fees/spec.md", r.Scenarios[0].File)
			gotest.Equal(it, 3, r.Scenarios[0].Line)
			gotest.Equal(it, "Charge one fee", r.Scenarios[0].Title)
		})
		w.It("shows the next action and the comparison limits above the detailed text and Markdown reports", func(it *gotest.T) {
			for _, format := range []string{"text", "md"} {
				run := auditIn(it, dir, cache, append(args, "--format="+format)...)
				gotest.Equal(it, 0, run.Exit, run.Stderr)
				gotest.Regexp(it, "(?is)base stream unreadable.*Next.*assertions.*[\\n#] *weakenings", run.Stdout)
				gotest.Contains(it, run.Stdout, "specs/fees/spec.md")
				if format == "md" {
					gotest.Contains(it, run.Stdout, "[Full audit](#full-audit)")
				}
			}
		})
		w.It("links to the tested commit on GitHub Actions with literal percent signs in the scenario path escaped", func(it *gotest.T) {
			env := append(outside(tmp), "GOTEST_CACHE_DIR="+cache, "GITHUB_WORKSPACE="+tmp,
				"GITHUB_SERVER_URL=https://github.example/git", "GITHUB_REPOSITORY=team/shop", "GITHUB_SHA=abc123")
			run, err := testkit.RunCLIWithEnv(it.Context(), dir, env, append([]string{"audit", "--format=json"}, args...)...)
			gotest.NoError(it, err)
			gotest.Equal(it, 0, run.Exit, run.Stderr)
			gotest.Contains(it, run.Stdout, "https://github.example/git/team/shop/blob/abc123/repo%2520/specs/fees/spec.md#L3")
		})
	})
}

func (s *AuditEvidenceTestSuite) TestHeaderOnlyProfile(t *gotest.T) {
	t.When("audit receives a coverage profile consisting of its mode header", func(w *gotest.T) {
		w.It("retains the review and reports the uncovered production files without crediting any coverage", func(it *gotest.T) {
			file := filepath.Join(it.TempDir(), "empty.cover")
			gotest.NoError(it, os.WriteFile(file, []byte("mode: atomic\n"), 0o600))
			args := []string{"--coverage=" + file, "--diff=" + filepath.Join(s.proof, "shop.diff"), "--format=json", "--fail-on=unproven"}
			run := s.cli(it, args...)
			gotest.Equal(it, 1, run.Exit, run.Stderr)
			gotest.Contains(it, run.Stdout, `"review":{`)
			gotest.Contains(it, run.Stdout, `"coverage":false`)
			gotest.NotContains(it, run.Stdout, `"coverage":true`)
			gotest.NoError(it, os.WriteFile(file, []byte("unreadable\n"), 0o600))
			gotest.Equal(it, 2, s.cli(it, args...).Exit)
		})
	})
}
