package main_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	. "github.com/mvrahden/go-test/cmd/gotest"
	"github.com/mvrahden/go-test/internal/gotestaudit"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
)

type AuditBaselineSelectionTestSuite struct{}

func (*AuditBaselineSelectionTestSuite) TestHistory(t *gotest.T) {
	clean := false
	now := time.Now()
	commit := strings.Repeat("a", 40)
	dir := t.TempDir()
	manifest := protocol.Manifest{Dirty: &clean, Commit: commit, Version: "v1", GoVersion: "go1.27", BuildContext: strings.Repeat("b", 64)}
	tally := protocol.Tally{Passed: 1}
	rec := protocol.RunRecord{Manifest: manifest, Time: now, Result: protocol.RunResult{
		Packages: tally, Tests: &tally, Behaviors: &tally,
		Suites: []protocol.SuiteScope{{Package: "shop", Test: "TestShopTestSuite", Status: protocol.ScopeComplete}},
	}}
	data, err := gotestrunner.EncodeReview(&rec, []gotestrunner.ReviewCase{{Package: "shop", Test: "TestShopTestSuite"}})
	gotest.NoError(t, err)
	digest := sha256.Sum256(data)
	rec.ReviewDigest = hex.EncodeToString(digest[:])
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "original.baseline"), data, 0o600))
	id, why := gotestrunner.ReviewRun(&rec.Manifest, &rec.Result, true)
	gotest.Empty(t, why)
	head := &gotestaudit.Record{Packages: []gotestaudit.Package{{Path: "shop", Suites: []gotestaudit.Suite{{Name: "ShopTestSuite"}}}}}
	history := []gotestrunner.KeptRun{{ID: "imported", Record: rec}, {ID: "expired", Record: rec}, {ID: "original", Record: rec}}
	history[0].Record.Imported = true
	history[1].Record.Time = now.Add(-gotestrunner.HistoryAge - time.Hour)
	latest := ExportLocalReviewHead(history, head, commit)
	gotest.Equal(t, &history[2], latest)
	b, why := ExportLocalReviewBase(dir, history, commit, &id, latest)
	gotest.Zero(t, b)
	gotest.NotEmpty(t, why)
	// After a new head, a newer base under different flags must not
	// hide the older compatible run, nor can a failed head be ignored.
	history[0].Record.Imported = false
	history[0].Record.Manifest.Build = []string{"-race"}
	latest = ExportLocalReviewHead(history, head, commit)
	b, why = ExportLocalReviewBase(dir, history, commit, &id, nil)
	gotest.Empty(t, why)
	gotest.NotZero(t, b)
	history[0].Record.Result.ExitCode = 1
	gotest.Equal(t, latest, ExportLocalReviewHead(history, head, commit))
	b, why = ExportLocalReviewBase(dir, history, strings.Repeat("c", 40), &id, nil)
	gotest.Zero(t, b)
	gotest.NotEmpty(t, why)
}
