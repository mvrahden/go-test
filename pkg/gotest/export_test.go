package gotest

import (
	"context"
	"os"
	"regexp"
	"testing"

	"github.com/mvrahden/go-test/internal/protocol"
)

func ExportTCtx(t *T) context.Context { return t.ctx }

// ExportExplodeSeeds and ExportSeeds expose F's buffered-seed logic without
// a *testing.F, which has no public constructor outside a real fuzz target.
func ExportExplodeSeeds(f *F, explode func(seed []any) ([]any, error)) ([][]any, error) {
	return f.explodeSeeds(explode)
}
func ExportSeeds(f *F) [][]any { return f.seeds }

var (
	ExportIsExternalPackage = isExternalPackage
	ExportSplitTestName     = splitTestName
	ExportExternalBySymbol  = externalBySymbol
	ExportSnapshotReadonly  = snapshotReadonly
	ExportPkgCache          = &pkgCache
)

var ExportDefaultSnapshotDir = defaultSnapshotDir

// ExportUnreadSections is what a suite's end notes on its snapshot files.
var ExportUnreadSections = unreadSections

// ExportRedirectSnapshots makes MatchSnapshot read and write its snapshots in
// dir until the returned restore runs.
func ExportRedirectSnapshots(dir string) (restore func()) {
	prev := snapshotDirFor
	snapshotDirFor = func(string) string { return dir }
	return func() { snapshotDirFor = prev }
}

// ExportMatchSnapshotFromPtest calls MatchSnapshot from this internal test
// file, so caller-package detection sees a ptest caller and picks no suffix.
func ExportMatchSnapshotFromPtest(t testingT, value any) { MatchSnapshot(t, value) }

// ExportCompiledPattern returns the regexp Regexp compiled and kept for
// pattern, if any.
func ExportCompiledPattern(pattern string) (*regexp.Regexp, bool) {
	compiledPatterns.RLock()
	defer compiledPatterns.RUnlock()
	re, ok := compiledPatterns.m[pattern]
	return re, ok
}

// ExportCompiledPatternCount counts the patterns Regexp keeps compiled.
func ExportCompiledPatternCount() int {
	compiledPatterns.RLock()
	defer compiledPatterns.RUnlock()
	return len(compiledPatterns.m)
}

// ExportMaxCompiledPatterns is how many compiled patterns Regexp keeps.
const ExportMaxCompiledPatterns = maxCompiledPatterns

// ExportEach runs body as one fuzz execution of f under t.
func ExportEach(f *F, t *testing.T, body func(*T)) { f.each(t, body) }

// ExportNamedR is the recorder a poll of the test named name hands its
// callback.
func ExportNamedR(name string) *R { return &R{name: name} }

// ExportReadsSubtests reports whether testing's record of subtests can be
// read.
func ExportReadsSubtests() bool { return subtestsField != nil }

// ExportWithoutSubtestRecord makes the package read testing as one without
// a record of subtests until restore is called.
func ExportWithoutSubtestRecord() (restore func()) {
	was := subtestsField
	subtestsField = nil
	return func() { subtestsField = was }
}

// ExportRanSubtests reports whether tt reads as having run a subtest.
func ExportRanSubtests(tt *testing.T) bool { return ranSubtests(tt) }

// ExportOpensCountsFile reports whether a process told to write its counts
// to path opens it.
func ExportOpensCountsFile(path string) bool {
	_ = os.Setenv(protocol.EnvAssertionsFile, path)
	f := openCountsFile()
	if f == nil {
		return false
	}
	_ = f.Close()
	return true
}
