package gotestrunner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mvrahden/go-test/internal/protocol"
)

// A checkout's runs live in runs/<key>/ under the gotest cache: last.json,
// the record --failed and --changed read, and history/, one file per run,
// newest last by name. Writers take runs/<key>/lock, so runs side by side
// in one checkout merge into last.json one at a time; each file is written
// by a rename, so a reader never sees half of one.

// Bounds of a checkout's history, applied on each write.
const (
	HistoryCount = 50
	HistoryAge   = 30 * 24 * time.Hour
)

// recordLockQuiet is how long a writer waits for the record lock before it
// says so: runs side by side queue on it for less at their end.
const recordLockQuiet = 2 * time.Second

// historyDir is where the runs made in dir keep their records.
func historyDir(root, dir string) string {
	return filepath.Join(filepath.Dir(recordPathIn(root, dir)), "history")
}

// HistoryDir is the absolute path of the directory the runs made in dir
// keep their records in, whether or not one exists yet.
func HistoryDir(dir string) (string, error) {
	root, err := cacheRoot()
	if err != nil {
		return "", err
	}
	return historyDirAbs(root, dir)
}

func historyDirAbs(root, dir string) (string, error) {
	return filepath.Abs(historyDir(root, dir))
}

// SaveRun records rec as the last run made in rec.Dir and keeps it in the
// checkout's history, with stream beside it when there is one; nil for
// none. With merge, last.json keeps the packages rec did not run, and
// their failed units, from the record before it. A merging run that ran no
// package leaves last.json as it is. now dates it. A wait for the records'
// lock is said on stderr and ends, the run unrecorded, with ctx.
func SaveRun(ctx context.Context, stderr io.Writer, rec protocol.RunRecord, merge bool, now time.Time, stream *RunStream, review []byte) error { //nolint:gocritic // hugeParam: once per run
	root, err := cacheRoot()
	if err != nil {
		return err
	}
	return saveRunIn(ctx, stderr, root, rec, merge, now, stream, review)
}

func saveRunIn(ctx context.Context, stderr io.Writer, root string, rec protocol.RunRecord, merge bool, now time.Time, stream *RunStream, review []byte) (err error) { //nolint:gocritic // hugeParam: once per run
	rec.Time = now.UTC()
	unlock, err := lockRuns(ctx, stderr, recordLockQuiet, root, rec.Dir)
	if err != nil {
		return err
	}
	defer unlock()
	id := recordID(now)
	// The stream is in place before a record names it.
	if path := stream.keepAs(id); path != "" {
		rec.EventsFile = path
		defer func() {
			if err != nil {
				_ = os.Remove(path)
			}
		}()
	}
	last := rec
	if merge {
		if before, err := readRecordIn(root, rec.Dir); err == nil {
			if len(rec.Packages) == 0 && len(rec.Failed) == 0 {
				return keep(root, rec, id, now, review)
			}
			last = mergeRecords(before, rec)
		}
	}
	if err := writeRecordIn(root, last); err != nil {
		return err
	}
	return keep(root, rec, id, now, review)
}

// ImportRun keeps rec, read from a saved stream, in its checkout's
// history; last.json is left as it is.
func ImportRun(rec protocol.RunRecord, now time.Time) error { //nolint:gocritic // hugeParam: once per import
	root, err := cacheRoot()
	if err != nil {
		return err
	}
	rec.Imported = true
	if rec.Time.IsZero() {
		rec.Time = now.UTC()
	}
	unlock, err := lockRuns(context.Background(), os.Stderr, recordLockQuiet, root, rec.Dir)
	if err != nil {
		return err
	}
	defer unlock()
	return keep(root, rec, recordID(now), now, nil)
}

// lockRuns takes the checkout's lock of its run records. A wait longer
// than quiet is said once on stderr, and ends with ctx.
func lockRuns(ctx context.Context, stderr io.Writer, quiet time.Duration, root, dir string) (func(), error) {
	base := filepath.Dir(recordPathIn(root, dir))
	path := filepath.Join(base, "lock")
	var once sync.Once
	say := func() {
		once.Do(func() {
			fmt.Fprintf(stderr, "gotest: the run's record waits for %s, which another process holds\n", path)
		})
	}
	for {
		// A clean may remove the directory while a run waits for it.
		if err := os.MkdirAll(base, 0o755); err != nil {
			return nil, err
		}
		unlock, err := waitRecordLock(ctx, path, quiet, say)
		if errors.Is(err, errLockReplaced) || errors.Is(err, os.ErrNotExist) {
			continue
		}
		return unlock, err
	}
}

// waitRecordLock takes the lock at path: at once when it is free, so a slow
// open is never said to be a wait; else for quiet whatever ctx says, then,
// having said that it waits, until ctx ends.
func waitRecordLock(ctx context.Context, path string, quiet time.Duration, say func()) (func(), error) {
	if unlock, err := tryLockFile(path); err == nil {
		return unlock, nil
	}
	first, cancel := context.WithTimeout(context.Background(), quiet)
	unlock, err := waitLockFile(first, path)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		return unlock, err
	}
	say()
	if unlock, err = waitLockFile(ctx, path); err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("stopped while waiting for %s", path)
	}
	return unlock, err
}

// mergeRecords is next over before: next's run, before's packages and
// failed units of the packages next did not run.
func mergeRecords(before, next protocol.RunRecord) protocol.RunRecord { //nolint:gocritic // hugeParam: once per run
	ran := map[string]bool{}
	for _, p := range next.Packages {
		ran[p.Package] = true
	}
	for _, u := range next.Failed {
		ran[u.Package] = true
	}
	out := next
	out.Packages = nil
	for _, p := range before.Packages {
		if !ran[p.Package] {
			out.Packages = append(out.Packages, p)
		}
	}
	out.Packages = append(out.Packages, next.Packages...)
	out.Failed = nil
	for _, u := range before.Failed {
		if !ran[u.Package] {
			out.Failed = append(out.Failed, u)
		}
	}
	out.Failed = append(out.Failed, next.Failed...)
	return out
}

// recordID names a record written at now among its history's, newest
// last by name.
func recordID(now time.Time) string {
	var salt [4]byte
	_, _ = rand.Read(salt[:])
	return fmt.Sprintf("%s-%d-%s", now.UTC().Format("20060102T150405.000000000Z"), os.Getpid(), hex.EncodeToString(salt[:]))
}

// keep writes rec into the history as id and prunes it: all but the newest
// HistoryCount, those older than HistoryAge, and the streams past the
// newest HistoryStreams.
func keep(root string, rec protocol.RunRecord, id string, now time.Time, review []byte) error { //nolint:gocritic // hugeParam: once per run
	if len(review) != 0 {
		rec.ReviewDigest = reviewDigest(review)
	}
	dir := historyDir(root, rec.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(dir, id+".json"), append(data, '\n')); err != nil {
		return err
	}
	if len(review) != 0 {
		_ = writeAtomic(filepath.Join(dir, id+".baseline"), review)
	}
	prune(dir, now)
	pruneStreams(dir, now)
	pruneReviews(dir)
	return nil
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil && cerr == nil {
		werr = os.Rename(tmp.Name(), path)
	}
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return errors.Join(werr, cerr)
	}
	return nil
}

// prune removes the records past the history's bounds, by the time each
// was written, which its name begins with.
func prune(dir string, now time.Time) {
	names := historyNames(dir)
	for i, name := range names {
		at, ok := recordTime(name)
		if i < len(names)-HistoryCount || ok && now.Sub(at) > HistoryAge {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// historyNames are the records of a history, oldest first.
func historyNames(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names
}

func recordTime(name string) (time.Time, bool) {
	stamp, _, ok := strings.Cut(name, "-")
	if !ok {
		return time.Time{}, false
	}
	at, err := time.Parse("20060102T150405.000000000Z", stamp)
	return at, err == nil
}

// KeptRun is one record of a checkout's history.
type KeptRun struct {
	// ID names the record among the checkout's: its file's name.
	ID     string
	Record protocol.RunRecord
}

// KeptRuns are the records the runs made in dir kept, newest first; a
// file that does not parse is left out, and a kept stream no longer there
// is not named.
func KeptRuns(dir string) ([]KeptRun, error) {
	root, err := cacheRoot()
	if err != nil {
		return nil, err
	}
	return keptRunsIn(root, dir), nil
}

func keptRunsIn(root, dir string) []KeptRun {
	hdir := historyDir(root, dir)
	abs, _ := filepath.Abs(hdir)
	names := historyNames(hdir)
	out := make([]KeptRun, 0, len(names))
	for i := len(names) - 1; i >= 0; i-- {
		data, err := os.ReadFile(filepath.Join(hdir, names[i])) //nolint:gosec // G304: a record under gotest's own cache
		if err != nil {
			continue
		}
		var rec protocol.RunRecord
		if json.Unmarshal(data, &rec) != nil {
			continue
		}
		if keptStreamGone(abs, rec.EventsFile) {
			rec.EventsFile = ""
		}
		out = append(out, KeptRun{ID: strings.TrimSuffix(names[i], ".json"), Record: rec})
	}
	return out
}

// ClearRuns removes the run records of every checkout whose lock no run
// holds: last.json and the history. It returns how many checkouts' records
// it removed and how many it left to a run writing them.
func ClearRuns() (removed, inUse int, dir string, err error) {
	root, err := cacheRoot()
	if err != nil {
		return 0, 0, "", err
	}
	removed, inUse = clearRunsIn(root)
	return removed, inUse, filepath.Join(root, "runs"), nil
}

func clearRunsIn(root string) (removed, inUse int) {
	runs := filepath.Join(root, "runs")
	entries, _ := os.ReadDir(runs)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		base := filepath.Join(runs, e.Name())
		lock := filepath.Join(base, "lock")
		unlock, err := tryLockFile(lock)
		if err != nil {
			inUse++
			continue
		}
		_ = os.RemoveAll(filepath.Join(base, "history"))
		_ = os.Remove(filepath.Join(base, "last.json"))
		removed++
		releaseEvicted(lock, unlock)
		_ = os.Remove(base)
	}
	return removed, inUse
}
