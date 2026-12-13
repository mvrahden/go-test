package gotestrunner_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// RunHistoryTestSuite: last.json and the history of one checkout, written
// by runs side by side.
type RunHistoryTestSuite struct{}

func (s *RunHistoryTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second}
}

// runOf is the record of a run of pkg alone in dir.
func runOf(dir, pkg, verdict string) protocol.RunRecord {
	rec := protocol.RunRecord{Dir: dir, Packages: []protocol.PackageVerdict{{Package: pkg, Verdict: verdict, InputHash: "h-" + pkg}}}
	if verdict == "fail" {
		rec.Failed = []protocol.FailedUnit{{Package: pkg, Test: "TestX/TestY"}}
	}
	return rec
}

func (s *RunHistoryTestSuite) TestMergingRuns(t *gotest.T) {
	t.When("--changed runs of different packages end side by side", func(w *gotest.T) {
		w.It("leaves last.json with every package's verdict and the history with every run", func(it *gotest.T) {
			cache := it.TempDir()
			const n = 24
			var wg sync.WaitGroup
			for i := range n {
				wg.Go(func() {
					gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, runOf("/work", fmt.Sprintf("p%02d", i), "pass"), true, time.Now()))
				})
			}
			wg.Wait()
			last, err := gotestrunner.ExportReadRecordIn(cache, "/work")
			gotest.NoError(it, err)
			var got []string
			for _, p := range last.Packages {
				got = append(got, p.Package)
			}
			slices.Sort(got)
			gotest.Len(it, got, n)
			gotest.Len(it, gotestrunner.ExportKeptRunsIn(cache, "/work"), n)
		})
	})
	t.When("a --changed run follows a run that failed another package", func(w *gotest.T) {
		w.It("keeps the other package's failed units, and drops those of a package it ran again", func(it *gotest.T) {
			cache := it.TempDir()
			now := time.Now()
			gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, runOf("/work", "a", "fail"), false, now))
			gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, runOf("/work", "b", "fail"), true, now.Add(time.Second)))
			gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, runOf("/work", "a", "pass"), true, now.Add(2*time.Second)))
			last, err := gotestrunner.ExportReadRecordIn(cache, "/work")
			gotest.NoError(it, err)
			gotest.Equal(it, []protocol.FailedUnit{{Package: "b", Test: "TestX/TestY"}}, last.Failed)
			gotest.Len(it, last.Packages, 2)
		})
	})
	t.When("a --changed run that ran no package follows a failed run", func(w *gotest.T) {
		w.It("leaves last.json as it was and keeps its own record in the history", func(it *gotest.T) {
			cache := it.TempDir()
			now := time.Now()
			failed := runOf("/work", "a", "fail")
			failed.Result.ExitCode = 1
			failed.Manifest.Args = []string{"./..."}
			gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, failed, false, now))
			empty := protocol.RunRecord{Dir: "/work", Manifest: protocol.Manifest{Args: []string{"--changed", "./b"}}}
			gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, empty, true, now.Add(time.Second)))
			last, err := gotestrunner.ExportReadRecordIn(cache, "/work")
			gotest.NoError(it, err)
			gotest.Equal(it, 1, last.Result.ExitCode)
			gotest.Equal(it, []string{"./..."}, last.Manifest.Args)
			gotest.Len(it, last.Failed, 1)
			gotest.Len(it, last.Packages, 1)
			gotest.Len(it, gotestrunner.ExportKeptRunsIn(cache, "/work"), 2)
		})
	})
	t.When("a run without --changed follows", func(w *gotest.T) {
		w.It("replaces last.json and lists the newest kept run first", func(it *gotest.T) {
			cache := it.TempDir()
			now := time.Now()
			gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, runOf("/work", "a", "pass"), false, now))
			gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, runOf("/work", "b", "pass"), false, now.Add(time.Second)))
			last, err := gotestrunner.ExportReadRecordIn(cache, "/work")
			gotest.NoError(it, err)
			gotest.Equal(it, []protocol.PackageVerdict{{Package: "b", Verdict: "pass", InputHash: "h-b"}}, last.Packages)
			kept := gotestrunner.ExportKeptRunsIn(cache, "/work")
			gotest.Len(it, kept, 2)
			gotest.Equal(it, "b", kept[0].Record.Packages[0].Package)
			removed, inUse := gotestrunner.ExportClearRunsIn(cache)
			gotest.Equal(it, []int{1, 0}, []int{removed, inUse})
			gotest.Empty(it, gotestrunner.ExportKeptRunsIn(cache, "/work"))
		})
	})
}

// waitNote is the writer a writer of the records tells of its wait, read
// while it waits.
type waitNote struct {
	mu sync.Mutex
	b  strings.Builder
}

func (w *waitNote) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *waitNote) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// lockTaken is what a call for a lock gave.
type lockTaken struct {
	unlock func()
	err    error
}

// taking is take's result, once it returns.
func taking(t *gotest.T, take func() (func(), error)) <-chan lockTaken {
	got := make(chan lockTaken, 1)
	gotest.Go(t, func() {
		unlock, err := take()
		got <- lockTaken{unlock, err}
	})
	return got
}

// within is what got gives; a call still waiting after 10s fails the test.
func within(t *gotest.T, got <-chan lockTaken) lockTaken {
	select {
	case g := <-got:
		return g
	case <-time.After(10 * time.Second):
		gotest.Fail(t, "the call for the lock is still waiting after 10s")
		return lockTaken{}
	}
}

// recordLockOf is a new cache, the path of its record lock of /work and the
// line a writer says of its wait for it.
func recordLockOf(t *gotest.T) (cache, path, line string) {
	cache = t.TempDir()
	path = filepath.Join(filepath.Dir(gotestrunner.ExportRecordPathIn(cache, "/work")), "lock")
	return cache, path, "gotest: the run's record waits for " + path + ", which another process holds\n"
}

// holdRecordLock takes the lock at path and returns its release.
func holdRecordLock(t *gotest.T, path string) (release func()) {
	gotest.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	release, err := gotestrunner.ExportLockFile(path)
	gotest.NoError(t, err)
	return release
}

// saidOnce returns once w holds line and nothing else.
func saidOnce(t *gotest.T, w *waitNote, line string) {
	gotest.Eventually(t, 10*time.Second, 10*time.Millisecond, func(poll *gotest.R) {
		gotest.Equal(poll, line, w.String())
	})
}

func (s *RunHistoryTestSuite) TestWaitingForTheRecordLock(t *gotest.T) {
	t.It("takes a free lock without a word", func(it *gotest.T) {
		cache, _, _ := recordLockOf(it)
		w := new(waitNote)
		// The product's quiet: a free lock taken on a loaded runner can take
		// longer than 10ms, and that would be said.
		unlock, err := gotestrunner.ExportLockRuns(context.Background(), w, 2*time.Second, cache, "/work")
		gotest.NoError(it, err)
		unlock()
		gotest.Empty(it, w.String())
	})
	t.It("says once that it waits, naming the lock, and takes it once it is free", func(it *gotest.T) {
		cache, path, line := recordLockOf(it)
		release := holdRecordLock(it, path)
		w := new(waitNote)
		got := taking(it, func() (func(), error) {
			return gotestrunner.ExportLockRuns(context.Background(), w, 10*time.Millisecond, cache, "/work")
		})
		saidOnce(it, w, line)
		release()
		g := within(it, got)
		gotest.NoError(it, g.err)
		g.unlock()
		gotest.Equal(it, line, w.String())
	})
	t.It("says nothing of a wait shorter than the quiet time", func(it *gotest.T) {
		cache, path, _ := recordLockOf(it)
		release := holdRecordLock(it, path)
		w := new(waitNote)
		got := taking(it, func() (func(), error) {
			return gotestrunner.ExportLockRuns(context.Background(), w, time.Minute, cache, "/work")
		})
		time.Sleep(200 * time.Millisecond) // the call waits by now, or is about to
		release()
		g := within(it, got)
		gotest.NoError(it, g.err)
		g.unlock()
		gotest.Empty(it, w.String())
	})
	t.It("ends the wait at a stop, naming the lock, the holder still holding", func(it *gotest.T) {
		cache, path, line := recordLockOf(it)
		release := holdRecordLock(it, path)
		w := new(waitNote)
		ctx, cancel := context.WithCancel(context.Background())
		got := taking(it, func() (func(), error) {
			return gotestrunner.ExportLockRuns(ctx, w, 10*time.Millisecond, cache, "/work")
		})
		saidOnce(it, w, line)
		cancel()
		g := within(it, got)
		release()
		gotest.Nil(it, g.unlock)
		gotest.Error(it, g.err)
		gotest.Equal(it, "stopped while waiting for "+path, g.err.Error())
		// The abandoned waiter gives back what it gets.
		again := within(it, taking(it, func() (func(), error) { return gotestrunner.ExportLockFile(path) }))
		gotest.NoError(it, again.err)
		again.unlock()
	})
	t.It("takes a free lock though the stop came first", func(it *gotest.T) {
		cache, _, _ := recordLockOf(it)
		w := new(waitNote)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		unlock, err := gotestrunner.ExportLockRuns(ctx, w, 10*time.Second, cache, "/work")
		gotest.NoError(it, err)
		unlock()
		gotest.Empty(it, w.String())
	})
}

func (s *RunHistoryTestSuite) TestTheHistoryDirectory(t *gotest.T) {
	t.It("is absolute and named before a run is kept", func(it *gotest.T) {
		got, err := gotestrunner.ExportHistoryDirIn(filepath.Join("rel", "cache"), "/work")
		gotest.NoError(it, err)
		gotest.True(it, filepath.IsAbs(got))
		gotest.Regexp(it, `[/\\]rel[/\\]cache[/\\]runs[/\\][0-9a-f]{16}[/\\]history$`, got)
	})
	t.It("holds a file for each run kept", func(it *gotest.T) {
		cache := it.TempDir()
		dir, err := gotestrunner.ExportHistoryDirIn(cache, "/work")
		gotest.NoError(it, err)
		now := time.Now()
		gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, runOf("/work", "a", "pass"), false, now))
		gotest.NoError(it, gotestrunner.ExportSaveRunIn(cache, runOf("/work", "b", "pass"), false, now.Add(time.Second)))
		entries, err := os.ReadDir(dir)
		gotest.NoError(it, err)
		var names []string
		for _, e := range entries {
			names = append(names, strings.TrimSuffix(e.Name(), ".json"))
		}
		var ids []string
		kept := gotestrunner.ExportKeptRunsIn(cache, "/work")
		for i := range kept {
			ids = append(ids, kept[i].ID)
		}
		slices.Reverse(ids)
		gotest.Equal(it, ids, names)
	})
}

// RecordLockOpenTestSuite: the record lock under a slow open. Sequential,
// since the hook that slows the open is the process's.
type RecordLockOpenTestSuite struct {
	restore func()
}

func (s *RecordLockOpenTestSuite) AfterEach(t *gotest.T) {
	if s.restore != nil {
		s.restore()
		s.restore = nil
	}
}

func (s *RecordLockOpenTestSuite) TestAFreeLockOpenedSlowly(t *gotest.T) {
	t.It("is taken without a word, though the open outlasts the quiet time", func(it *gotest.T) {
		cache, path, _ := recordLockOf(it)
		s.restore = gotestrunner.ExportLockOpened(func(p string) {
			if p == path {
				time.Sleep(100 * time.Millisecond)
			}
		})
		w := new(waitNote)
		unlock, err := gotestrunner.ExportLockRuns(context.Background(), w, 10*time.Millisecond, cache, "/work")
		gotest.NoError(it, err)
		unlock()
		gotest.Empty(it, w.String())
	})
}
