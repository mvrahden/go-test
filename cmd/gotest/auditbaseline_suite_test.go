package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	main "github.com/mvrahden/go-test/cmd/gotest"
	"github.com/mvrahden/go-test/internal/gotestaudit"
	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// AuditBaselineTestSuite compares the same two runs through the local history,
// a portable baseline and the original streams. Each audit runs in the checkout.
type AuditBaselineTestSuite struct{}

func (*AuditBaselineTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Timeout: 2 * time.Minute}
}

const reviewCases = `package shop

import "github.com/mvrahden/go-test/pkg/gotest"

type StockTestSuite struct{}

var orders = []struct{ Desc string }{{"one"}, {"last"}}

func (*StockTestSuite) TestOrders(t *gotest.T) {
	for row, order := range gotest.Each(t, orders) {
		gotest.NotEmpty(row, order.Desc)
	}
}
`

func (*AuditBaselineTestSuite) TestReviewSources(t *gotest.T) {
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	dir, files := t.TempDir(), t.TempDir()
	gotest.NoError(t, testkit.WriteModule(root, dir, "example.com/shop"))
	t.T().Chdir(dir)
	testkit.IsolateTempDir(t)
	t.Setenv("GOTEST_CACHE_DIR", filepath.Join(files, "cache"))
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GOWORK", "")
	git := func(args ...string) {
		out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput()
		gotest.NoError(t, err, "git %v: %s", args, out)
	}
	gotest.NoError(t, os.WriteFile("stock_test.go", []byte(reviewCases), 0o600))
	git("init", "-q")
	git("add", "-A")
	git("-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "base")

	base := filepath.Join(files, "base.jsonl")
	head := filepath.Join(files, "head.jsonl")
	compact := filepath.Join(files, "base.baseline")
	run := func(args ...string) {
		// The manifest records os.Args. The outer suite's -test.run would
		// otherwise make this complete run look like a filtered one.
		args = append(args, ".")
		outer := os.Args
		os.Args = append([]string{outer[0], "summary"}, args...)
		defer func() { os.Args = outer }()
		gotest.Zero(t, main.ExportRunSummary(main.Invocation{Args: args}))
	}
	run("--events-file="+base, "--save-baseline="+compact)
	before, code := main.ExportRecordWorkingTree([]string{"."}, nil)
	gotest.Zero(t, code)
	edited := strings.Replace(reviewCases, `, {"last"}`, "", 1)
	gotest.NoError(t, os.WriteFile("stock_test.go", []byte(edited), 0o600))
	run("--events-file=" + head)
	after, code := main.ExportRecordWorkingTree([]string{"."}, nil)
	gotest.Zero(t, code)

	audit := func(it *gotest.T, flags ...string) *gotestaudit.Document {
		doc, err := main.ExportAuditProof(before, after, append([]string{"--base=HEAD", "."}, flags...))
		gotest.NoError(it, err)
		return doc
	}
	t.It("reports the same missing row with each source of evidence", func(it *gotest.T) {
		local := audit(it)
		portable := audit(it, "--baseline="+compact, "--evidence="+head)
		streams := audit(it, "--base-evidence="+base, "--evidence="+head, "--baseline="+compact)
		gotest.NotZero(it, local.Baseline)
		gotest.NotZero(it, portable.Baseline)
		gotest.Equal(it, "local", local.Baseline.Origin)
		gotest.Empty(it, local.Baseline.Reason)
		gotest.Contains(it, local.Review.Evidence, "local baseline")
		gotest.Empty(it, local.Streams)
		gotest.Equal(it, "file", portable.Baseline.Origin)
		gotest.Empty(it, portable.Baseline.Reason)
		gotest.Contains(it, portable.Review.Evidence, "file baseline")
		gotest.Zero(it, streams.Baseline)
		gotest.NotZero(it, streams.RuntimeComparison)
		gotest.NotZero(it, local.RuntimeComparison)
		gotest.NotZero(it, portable.RuntimeComparison)
		rows := streams.RuntimeComparison.Rows
		gotest.Len(it, rows, 1)
		gotest.Len(it, rows[0].Missing, 1)
		gotest.Equal(it, []string{"TestStockTestSuite", "TestOrders", "last"}, rows[0].Missing[0].Path)
		gotest.Equal(it, rows, local.RuntimeComparison.Rows)
		gotest.Equal(it, rows, portable.RuntimeComparison.Rows)
	})
	t.It("keeps a missing explicit file from silently selecting the cached base", func(it *gotest.T) {
		d := audit(it, "--baseline="+filepath.Join(files, "missing.baseline"))
		gotest.NotZero(it, d.Baseline)
		gotest.Equal(it, "file", d.Baseline.Origin)
		gotest.NotEmpty(it, d.Baseline.Reason)
		gotest.Contains(it, d.Review.Evidence, d.Baseline.Reason)
		gotest.Zero(it, d.RuntimeComparison)
	})
}
