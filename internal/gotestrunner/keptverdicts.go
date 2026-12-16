package gotestrunner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/protocol"
)

// Every checkout's verdicts are kept in verdicts/ under the gotest cache,
// one file per package and input hash, so a verdict outlives the run that
// replaced last.json and serves every checkout of the module. Writers take
// verdicts/lock and write by a rename; readers take no lock.

// Bounds of the kept verdicts.
const (
	KeptPerHash  = 8
	KeptAge      = 30 * 24 * time.Hour
	KeptFiles    = 2000
	keptPruneGap = time.Hour
)

// KeptVerdict is one verdict kept for a package and input hash.
type KeptVerdict struct {
	// Verdict is pass, skip or fail.
	Verdict string `json:"Verdict"`
	// Narrowed marks a failure of a part of the tests; a pass of a part is
	// never kept.
	Narrowed bool                     `json:"Narrowed,omitempty"`
	Mode     *protocol.VerdictMode    `json:"Mode,omitempty"`
	Inputs   *protocol.ObservedInputs `json:"Inputs,omitempty"`
	// Started is when the run that took it began; Time when it was kept.
	Started time.Time `json:"Started"`
	Time    time.Time `json:"Time"`
}

// keptFile is one package and input hash's verdicts, oldest run first.
type keptFile struct {
	Package   string        `json:"Package"`
	InputHash string        `json:"InputHash"`
	Verdicts  []KeptVerdict `json:"Verdicts"`
}

func keptDir(root string) string { return filepath.Join(root, "verdicts") }

func keptPath(root, pkg, hash string) string {
	sum := sha256.Sum256([]byte(pkg + "\x00" + hash))
	key := hex.EncodeToString(sum[:16])
	return filepath.Join(keptDir(root), key[:2], key+".json")
}

// KeepVerdicts keeps the verdicts of a run that started at started, each
// with its input hash; one without a hash is left out. now dates them. A
// wait for the lock is said on stderr and ends, nothing kept, with ctx.
func KeepVerdicts(ctx context.Context, stderr io.Writer, pkgs []protocol.PackageVerdict, started, now time.Time) error {
	root, err := cacheRoot()
	if err != nil {
		return err
	}
	return keepVerdictsIn(ctx, stderr, root, pkgs, started, now)
}

func keepVerdictsIn(ctx context.Context, stderr io.Writer, root string, pkgs []protocol.PackageVerdict, started, now time.Time) error {
	var keep []protocol.PackageVerdict
	for _, p := range pkgs {
		if p.InputHash != "" && (p.Verdict == "fail" || !p.Narrowed) {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		return nil
	}
	unlock, err := lockKept(ctx, stderr, root)
	if err != nil {
		return err
	}
	defer unlock()
	for _, p := range keep {
		path := keptPath(root, p.Package, p.InputHash)
		f := readKept(path)
		if f.Package != p.Package || f.InputHash != p.InputHash {
			f = keptFile{Package: p.Package, InputHash: p.InputHash}
		}
		f.Verdicts = addKept(f.Verdicts, KeptVerdict{Verdict: p.Verdict, Narrowed: p.Narrowed, Mode: p.Mode, Inputs: p.Inputs, Started: started.UTC(), Time: now.UTC()}, now)
		data, err := json.Marshal(f)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := writeAtomic(path, append(data, '\n')); err != nil {
			return err
		}
	}
	pruneKept(root, now, KeptFiles)
	return nil
}

// addKept adds v to vs: a failure drops the passes of runs that started
// before it; vs stays ordered by start, its newest KeptPerHash within
// KeptAge.
func addKept(vs []KeptVerdict, v KeptVerdict, now time.Time) []KeptVerdict { //nolint:gocritic // hugeParam: once per package of a run
	out := slices.DeleteFunc(slices.Clone(vs), func(k KeptVerdict) bool {
		return now.Sub(k.Time) > KeptAge || v.Verdict == "fail" && k.Verdict != "fail" && k.Started.Before(v.Started)
	})
	out = append(out, v)
	slices.SortStableFunc(out, func(a, b KeptVerdict) int { return a.Started.Compare(b.Started) })
	if len(out) > KeptPerHash {
		out = out[len(out)-KeptPerHash:]
	}
	return out
}

// readKept reads a kept file; the zero value for none, or one that does
// not parse.
func readKept(path string) keptFile {
	var f keptFile
	data, err := os.ReadFile(path) //nolint:gosec // G304: gotest's own cache
	if err != nil || json.Unmarshal(data, &f) != nil {
		return keptFile{}
	}
	return f
}

// KeptVerdictsOf are the verdicts kept for pkg at hash, newest run first.
func KeptVerdictsOf(pkg, hash string) []KeptVerdict {
	root, err := cacheRoot()
	if err != nil || hash == "" {
		return nil
	}
	return keptVerdictsIn(root, pkg, hash)
}

func keptVerdictsIn(root, pkg, hash string) []KeptVerdict {
	f := readKept(keptPath(root, pkg, hash))
	if f.Package != pkg || f.InputHash != hash {
		return nil
	}
	out := slices.Clone(f.Verdicts)
	slices.Reverse(out)
	return out
}

// lockKept takes the lock of the kept verdicts. A wait longer than
// recordLockQuiet is said once on stderr, and ends with ctx.
func lockKept(ctx context.Context, stderr io.Writer, root string) (func(), error) {
	dir := keptDir(root)
	for {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		said := false
		unlock, err := waitRecordLock(ctx, filepath.Join(dir, "lock"), recordLockQuiet, func() {
			if !said {
				said = true
				_, _ = io.WriteString(stderr, "gotest: the run's verdicts wait for "+filepath.Join(dir, "lock")+", which another process holds\n")
			}
		})
		if errors.Is(err, errLockReplaced) || errors.Is(err, os.ErrNotExist) {
			continue
		}
		return unlock, err
	}
}

// pruneKept removes, at most once per keptPruneGap, the files not written
// within KeptAge and the oldest past limit.
func pruneKept(root string, now time.Time, limit int) {
	stamp := filepath.Join(keptDir(root), "pruned")
	if info, err := os.Stat(stamp); err == nil && now.Sub(info.ModTime()) < keptPruneGap {
		return
	}
	_ = os.WriteFile(stamp, nil, 0o600)
	type kept struct {
		path string
		at   time.Time
	}
	var files []kept
	_ = filepath.WalkDir(keptDir(root), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil //nolint:nilerr // an entry that cannot be read is left
		}
		if info, err := d.Info(); err == nil {
			files = append(files, kept{path, info.ModTime()})
		}
		return nil
	})
	slices.SortFunc(files, func(a, b kept) int { return b.at.Compare(a.at) })
	for i, f := range files {
		if i >= limit || now.Sub(f.at) > KeptAge {
			_ = os.Remove(f.path)
		}
	}
}

// ClearKeptVerdicts removes the kept verdicts unless a run holds their
// lock; it reports whether it did, and where they are.
func ClearKeptVerdicts() (bool, string, error) {
	root, err := cacheRoot()
	if err != nil {
		return false, "", err
	}
	return clearKeptIn(root), keptDir(root), nil
}

// clearKeptIn removes the kept verdicts unless a run holds their lock; it
// reports whether it did.
func clearKeptIn(root string) bool {
	dir := keptDir(root)
	if _, err := os.Stat(dir); err != nil {
		return true
	}
	lock := filepath.Join(dir, "lock")
	unlock, err := tryLockFile(lock)
	if err != nil {
		return false
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != "lock" {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	releaseEvicted(lock, unlock)
	_ = os.Remove(dir)
	return true
}
