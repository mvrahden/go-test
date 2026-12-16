package gotestrunner_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// KeptVerdictsTestSuite: the verdicts kept by package and input hash.
type KeptVerdictsTestSuite struct{}

func (s *KeptVerdictsTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second}
}

var keptT0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// keepOne keeps pkg's verdict at hash h for a run that started at minute m.
func keepOne(t *gotest.T, root, pkg, verdict string, narrowed bool, m int) {
	at := keptT0.Add(time.Duration(m) * time.Minute)
	v := protocol.PackageVerdict{Package: pkg, Verdict: verdict, InputHash: "h", Narrowed: narrowed, Mode: &protocol.VerdictMode{}}
	gotest.NoError(t, gotestrunner.ExportKeepVerdictsIn(context.Background(), io.Discard, root, []protocol.PackageVerdict{v}, at, at.Add(time.Second)))
}

// keptOf is the verdicts kept for pkg at h, newest run first, as
// "<verdict>@<minute>".
func keptOf(root, pkg string) []string {
	var out []string
	for _, k := range gotestrunner.ExportKeptVerdictsIn(root, pkg, "h") {
		out = append(out, fmt.Sprintf("%s@%d", k.Verdict, int(k.Started.Sub(keptT0).Minutes())))
	}
	return out
}

func (s *KeptVerdictsTestSuite) TestWhatAFailureDrops(t *gotest.T) {
	root := t.TempDir()
	keepOne(t, root, "m/a", "pass", false, 1)
	keepOne(t, root, "m/a", "pass", false, 5)
	keepOne(t, root, "m/a", "fail", false, 3) // written last, its run started before the second pass
	gotest.Equal(t, []string{"pass@5", "fail@3"}, keptOf(root, "m/a"))
}

func (s *KeptVerdictsTestSuite) TestWhatIsNotKept(t *gotest.T) {
	root := t.TempDir()
	keepOne(t, root, "m/a", "pass", true, 1)
	keepOne(t, root, "m/b", "pass", false, 1)
	keepOne(t, root, "m/b", "fail", true, 2)
	gotest.Empty(t, keptOf(root, "m/a"))
	gotest.Equal(t, []string{"fail@2"}, keptOf(root, "m/b"))
	unhashed := t.TempDir()
	gotest.NoError(t, gotestrunner.ExportKeepVerdictsIn(context.Background(), io.Discard, unhashed, []protocol.PackageVerdict{{Package: "m/c", Verdict: "pass"}}, keptT0, keptT0))
	_, err := os.Stat(filepath.Join(unhashed, "verdicts"))
	gotest.ErrorIs(t, err, os.ErrNotExist)
}

func (s *KeptVerdictsTestSuite) TestTheBounds(t *gotest.T) {
	root := t.TempDir()
	for m := range 10 {
		keepOne(t, root, "m/a", "pass", false, m)
	}
	gotest.Equal(t, []string{"pass@9", "pass@8", "pass@7", "pass@6", "pass@5", "pass@4", "pass@3", "pass@2"}, keptOf(root, "m/a"))
	late := keptT0.Add(gotestrunner.KeptAge + time.Hour)
	v := protocol.PackageVerdict{Package: "m/a", Verdict: "pass", InputHash: "h", Mode: &protocol.VerdictMode{}}
	gotest.NoError(t, gotestrunner.ExportKeepVerdictsIn(context.Background(), io.Discard, root, []protocol.PackageVerdict{v}, late, late))
	gotest.Len(t, keptOf(root, "m/a"), 1)
}

func (s *KeptVerdictsTestSuite) TestPruning(t *gotest.T) {
	root := t.TempDir()
	for i := range 5 {
		keepOne(t, root, fmt.Sprintf("m/p%d", i), "pass", false, i)
		past := time.Now().Add(-time.Duration(5-i) * time.Hour)
		gotest.NoError(t, os.Chtimes(gotestrunner.ExportKeptPath(root, fmt.Sprintf("m/p%d", i), "h"), past, past))
	}
	stale := time.Now().Add(-gotestrunner.KeptAge - time.Hour)
	gotest.NoError(t, os.Chtimes(gotestrunner.ExportKeptPath(root, "m/p4", "h"), stale, stale))
	gotest.NoError(t, os.Remove(filepath.Join(root, "verdicts", "pruned")))
	gotestrunner.ExportPruneKept(root, time.Now(), 3)
	var left []string
	for i := range 5 {
		if len(keptOf(root, fmt.Sprintf("m/p%d", i))) > 0 {
			left = append(left, fmt.Sprintf("m/p%d", i))
		}
	}
	gotest.Equal(t, []string{"m/p1", "m/p2", "m/p3"}, left, "the oldest past the limit and the one past KeptAge go")
}

func (s *KeptVerdictsTestSuite) TestRunsSideBySide(t *gotest.T) {
	root := t.TempDir()
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			v := protocol.PackageVerdict{Package: "m/a", Verdict: "pass", InputHash: "h", Mode: &protocol.VerdictMode{}}
			at := keptT0.Add(time.Duration(i) * time.Minute)
			_ = gotestrunner.ExportKeepVerdictsIn(context.Background(), io.Discard, root, []protocol.PackageVerdict{v, {Package: fmt.Sprintf("m/b%d", i), Verdict: "pass", InputHash: "h"}}, at, at)
		})
	}
	wg.Wait()
	gotest.Len(t, keptOf(root, "m/a"), gotestrunner.KeptPerHash)
	for i := range 12 {
		gotest.Len(t, keptOf(root, fmt.Sprintf("m/b%d", i)), 1)
	}
}

func (s *KeptVerdictsTestSuite) TestClearing(t *gotest.T) {
	root := t.TempDir()
	keepOne(t, root, "m/a", "pass", false, 1)
	unlock, err := gotestrunner.ExportLockKept(context.Background(), io.Discard, root)
	gotest.NoError(t, err)
	busy := gotestrunner.ExportClearKeptIn(root)
	kept := keptOf(root, "m/a")
	unlock()
	gotest.False(t, busy)
	gotest.Len(t, kept, 1)
	gotest.True(t, gotestrunner.ExportClearKeptIn(root))
	gotest.Empty(t, keptOf(root, "m/a"))
}
