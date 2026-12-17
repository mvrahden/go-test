package gotestrunner

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mvrahden/go-test/internal/control"
	"github.com/mvrahden/go-test/internal/protocol"
)

// What a suite process reads is what its test log names: the log a test
// binary writes for -test.testlogfile, as go test reads it to cache a
// result. Each name is digested as soon as the process ends.

// testlogMagic opens every test log.
const testlogMagic = "# test log\n"

// Why a package's inputs cannot all be seen.
const (
	blindSpawned    = "a program started"
	blindRuntime    = "its runtime cannot say whether it started a program"
	blindShared     = "it binds a shared fixture"
	blindExec       = "it ran under -exec"
	blindGiven      = "-test.testlogfile was given"
	blindNoLog      = "it wrote no whole test log"
	blindCutShort   = "it was cut short"
	blindBench      = "it ran benchmarks"
	blindNoKey      = "the gotest cache keeps no key"
	blindUnobserved = "it was not observed"
	blindChangedAt  = "a file changed while it ran: "
)

// changedSince reports whether a file's mtime says it changed at or after
// started, a zero started saying nothing. The content digest makes the
// check needed only for a write after the test read the file: 100ms covers
// a clock that stamps mtimes coarsely, 2s a file system that keeps whole
// seconds, as one whose mtime has no fraction does.
func changedSince(mtime, started time.Time) bool {
	if started.IsZero() {
		return false
	}
	slack := 100 * time.Millisecond
	if mtime.Nanosecond() == 0 {
		slack = 2 * time.Second
	}
	return !mtime.Before(started.Add(-slack))
}

// maxHashed is the largest file read whole; a larger one is digested by
// its size and mtime.
const maxHashed = 64 << 20

// runEnv are variables gotest sets for each run, or PWD, which names the
// place: none is an input. GOTEST_CI is the verdict's mode.
var runEnv = map[string]bool{
	control.Env:                   true,
	protocol.EnvAssertionsFile:    true,
	protocol.EnvSharedStateFile:   true,
	protocol.EnvSharedProtocolFD:  true,
	protocol.EnvExclusiveHeld:     true,
	protocol.EnvCI:                true,
	"GOCOVERDIR":                  true,
	"GOTEST_TEARDOWN_BUDGET_FILE": true,
	"GOTEST_STOP_FILE":            true,
	"PWD":                         true,
}

// runtimeEnv are read by the Go runtime, or the race runtime, without a
// line in the log.
var runtimeEnv = []string{"GODEBUG", "GOGC", "GOMAXPROCS", "GOMEMLIMIT", "GOTRACEBACK", "GORACE"}

// Observer has a run's suite processes write their test logs and digests
// what they name.
type Observer struct {
	dir    string
	key    []byte
	keyErr error
	n      atomic.Int64
	sums   sync.Map // "<path> <size> <mtime>" → content digest
}

// newObserver keeps the logs in dir, which it creates.
func newObserver(dir string) *Observer {
	o := &Observer{dir: dir}
	o.key, o.keyErr = inputsKey(true)
	_ = os.MkdirAll(dir, 0o755)
	return o
}

// logFile is the test log path for one more process.
func (o *Observer) logFile() string {
	return filepath.Join(o.dir, strconv.FormatInt(o.n.Add(1), 10)+".log")
}

// blindBefore is why a process of t cannot be observed whatever it reads;
// "" when it can.
func blindBefore(t *SuiteTarget, env []string) string {
	switch {
	case givesTestLog(t.RunFlags):
		return blindGiven
	case t.Bench:
		return blindBench
	case len(t.Exec) > 0:
		return blindExec
	case hasEnv(env, protocol.EnvSharedStateFile):
		return blindShared
	}
	return ""
}

// givesTestLog reports whether flags hold a -test.testlogfile of the user's.
func givesTestLog(flags []string) bool {
	return slices.ContainsFunc(flags, func(f string) bool {
		name, _, _ := strings.Cut(strings.TrimLeft(f, "-"), "=")
		return name == "test.testlogfile"
	})
}

func hasEnv(env []string, name string) bool {
	return slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, name+"=") })
}

// observed is what a process of t read, by its log at path: blind for a
// reason before the log is read.
func (o *Observer) observed(t *SuiteTarget, env []string, path string, r *SuiteResult) *protocol.ObservedInputs {
	blind := func(why string) *protocol.ObservedInputs { return &protocol.ObservedInputs{Blind: why} }
	switch {
	case r.CutShort || r.StoppedBy != "":
		return blind(blindCutShort)
	case r.Spawned:
		return blind(blindSpawned)
	case r.Hello < control.SpawnedSince:
		return blind(blindRuntime)
	case o.keyErr != nil:
		return blind(blindNoKey)
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: the log this run named
	if err != nil {
		return blind(blindNoLog)
	}
	in, ok := o.digest(data, t.Dir, env, r.Started)
	if !ok {
		return blind(blindNoLog)
	}
	return in
}

// digest reads a test log of a process that started at started in dir under
// env; false for a log that is not whole.
func (o *Observer) digest(data []byte, dir string, env []string, started time.Time) (*protocol.ObservedInputs, bool) {
	body, ok := bytes.CutPrefix(data, []byte(testlogMagic))
	if !ok || len(body) > 0 && body[len(body)-1] != '\n' {
		return nil, false
	}
	in := &protocol.ObservedInputs{Env: map[string]string{}, Files: map[string]string{}}
	for _, name := range runtimeEnv {
		in.Env[name] = envDigest(o.key, env, name)
	}
	root := moduleRoot(dir)
	pwd := dir
	for line := range strings.SplitSeq(strings.TrimSuffix(string(body), "\n"), "\n") {
		if line == "" {
			continue
		}
		op, name, found := strings.Cut(line, " ")
		if !found {
			return nil, false
		}
		switch op {
		case "getenv":
			if !runEnv[name] {
				in.Env[name] = envDigest(o.key, env, name)
			}
			continue
		case "chdir":
			pwd = name
		case "open", "stat":
			// On Windows the null device is a bare name, NUL in any case,
			// that reads as a file in the directory.
			if strings.EqualFold(name, os.DevNull) {
				continue
			}
		default:
			return nil, false
		}
		abs := name
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(pwd, abs)
		}
		rel, inside := relTo(root, abs)
		if !inside {
			continue
		}
		sum, recent := o.pathDigest(op, abs, started)
		if recent {
			in.Blind = blindChangedAt + rel
			return in, true
		}
		in.Files[op+" "+rel] = sum
	}
	return in, true
}

// envDigest is the keyed digest of name's value in env, set or not.
func envDigest(key []byte, env []string, name string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(name))
	mac.Write([]byte{0})
	if v, ok := lookupEnv(env, name); ok {
		mac.Write([]byte{1})
		mac.Write([]byte(v))
	}
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

// lookupEnv is name's value in env, the last one winning as exec does.
func lookupEnv(env []string, name string) (string, bool) {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], name+"="); ok {
			return v, true
		}
	}
	return "", false
}

// pathDigest is the digest of what is at abs as op saw it, and whether it
// changed at or after started; a zero started checks nothing.
func (o *Observer) pathDigest(op, abs string, started time.Time) (string, bool) {
	var b strings.Builder
	info, err := os.Stat(abs)
	recent := err == nil && changedSince(info.ModTime(), started)
	switch {
	case err != nil:
		b.WriteString("missing\n")
	case info.IsDir() && op == "open":
		b.WriteString("dir\n")
		b.WriteString(listing(abs))
	case info.IsDir():
		b.WriteString("dir\n")
		recent = false // stat sees no entries
	case info.Mode().IsRegular():
		b.WriteString("file " + o.content(abs, info) + "\n")
	default:
		b.WriteString("irregular " + info.Mode().Type().String() + "\n")
	}
	if op == "stat" {
		if li, err := os.Lstat(abs); err == nil && li.Mode()&fs.ModeSymlink != 0 {
			target, _ := os.Readlink(abs)
			b.WriteString("link " + target + "\n")
		}
	}
	return digestString(b.String()), recent
}

// content is the digest of a regular file's bytes, made once per size and
// mtime.
func (o *Observer) content(abs string, info fs.FileInfo) string {
	key := fmt.Sprintf("%s %d %d", abs, info.Size(), info.ModTime().UnixNano())
	if sum, ok := o.sums.Load(key); ok {
		return sum.(string)
	}
	sum := fileContent(abs, info)
	o.sums.Store(key, sum)
	return sum
}

func fileContent(abs string, info fs.FileInfo) string {
	if info.Size() > maxHashed {
		return fmt.Sprintf("size %d mtime %d", info.Size(), info.ModTime().UnixNano())
	}
	f, err := os.Open(abs) //nolint:gosec // G304: a file a test read
	if err != nil {
		return "unreadable"
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "unreadable"
	}
	return hex.EncodeToString(h.Sum(nil))
}

// listing is a directory's entries: names, kinds and the sizes of files.
func listing(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "unreadable\n"
	}
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.Name() + " " + e.Type().String())
		if e.Type().IsRegular() {
			if info, err := e.Info(); err == nil {
				b.WriteString(" " + strconv.FormatInt(info.Size(), 10))
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

func digestString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:32]
}

// moduleRoot is where a package in dir keeps what its tests may read: the
// directory of its go.mod, or of a go.work above that. Without either,
// dir itself.
func moduleRoot(dir string) string {
	if root, ok := rootCache.Load(dir); ok {
		return root.(string)
	}
	root := dir
	for d := dir; ; {
		if fileExists(filepath.Join(d, "go.mod")) {
			root = d
			break
		}
		up := filepath.Dir(d)
		if up == d {
			break
		}
		d = up
	}
	for d := root; ; {
		if fileExists(filepath.Join(d, "go.work")) {
			root = d
			break
		}
		up := filepath.Dir(d)
		if up == d {
			break
		}
		d = up
	}
	rootCache.Store(dir, root)
	return root
}

var rootCache sync.Map

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// relTo is abs as root names it, slash-separated; false outside root.
func relTo(root, abs string) (string, bool) {
	rel, err := filepath.Rel(root, filepath.Clean(abs))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// inputsKey is the key env digests are made with, kept in the gotest cache;
// with create, made there when it is missing.
func inputsKey(create bool) ([]byte, error) {
	root, err := cacheRoot()
	if err != nil {
		return nil, err
	}
	return inputsKeyIn(root, create)
}

func inputsKeyIn(root string, create bool) ([]byte, error) {
	path := filepath.Join(root, "inputs.key")
	if key, err := os.ReadFile(path); err == nil && len(key) == 32 { //nolint:gosec // G304: gotest's own cache
		return key, nil
	} else if !create {
		return nil, errors.Join(err, errors.New("no key"))
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	tmp, err := os.CreateTemp(root, ".inputs.key-*")
	if err != nil {
		return nil, err
	}
	_, werr := tmp.Write(key)
	cerr := tmp.Close()
	// The first key in place wins: a run making one beside this keeps it.
	if werr == nil && cerr == nil {
		werr = os.Link(tmp.Name(), path)
	}
	_ = os.Remove(tmp.Name())
	if werr != nil && !errors.Is(werr, fs.ErrExist) {
		return nil, errors.Join(werr, cerr)
	}
	key, err = os.ReadFile(path) //nolint:gosec // G304: gotest's own cache
	if err != nil || len(key) != 32 {
		return nil, errors.Join(err, errors.New("the key is not whole"))
	}
	return key, nil
}

// unite adds b to a, what two processes of one package read: a blind one
// makes both blind, and one input digested two ways means it changed
// between them.
func unite(a, b *protocol.ObservedInputs) *protocol.ObservedInputs {
	if a == nil {
		return b
	}
	if a.Blind != "" {
		return a
	}
	if b.Blind != "" {
		return b
	}
	out := &protocol.ObservedInputs{Env: map[string]string{}, Files: map[string]string{}}
	for _, m := range []map[string]string{a.Env, b.Env} {
		for k, v := range m {
			if w, ok := out.Env[k]; ok && w != v {
				return &protocol.ObservedInputs{Blind: blindChangedAt + "$" + k}
			}
			out.Env[k] = v
		}
	}
	for _, m := range []map[string]string{a.Files, b.Files} {
		for k, v := range m {
			if w, ok := out.Files[k]; ok && w != v {
				_, rel, _ := strings.Cut(k, " ")
				return &protocol.ObservedInputs{Blind: blindChangedAt + rel}
			}
			out.Files[k] = v
		}
	}
	return out
}

// SuiteEnv is the environment a run's suite processes start from.
func SuiteEnv(updateSnapshots, ci bool) []string {
	// A file an outer run asked for is not this run's; askCounts names its own.
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, protocol.EnvAssertionsFile+"=") })
	if updateSnapshots {
		env = append(env, protocol.EnvUpdateSnapshots+"=1")
	}
	if ci {
		env = append(env, protocol.EnvCI+"=1")
	}
	return env
}

// InputsChanged is the first of in that differs now for a package in dir
// whose suites would start under env: "$NAME" for a variable, a
// module-relative path for a file; "" when none does.
func InputsChanged(in *protocol.ObservedInputs, dir string, env []string) string {
	var key []byte
	if len(in.Env) > 0 {
		k, err := inputsKey(false)
		if err != nil {
			return "the gotest cache's key"
		}
		key = k
	}
	return inputsChanged(key, in, dir, env)
}

func inputsChanged(key []byte, in *protocol.ObservedInputs, dir string, env []string) string {
	for _, name := range slices.Sorted(maps.Keys(in.Env)) {
		if envDigest(key, env, name) != in.Env[name] {
			return "$" + name
		}
	}
	root := moduleRoot(dir)
	o := &Observer{}
	for _, k := range slices.Sorted(maps.Keys(in.Files)) {
		op, rel, _ := strings.Cut(k, " ")
		if sum, _ := o.pathDigest(op, filepath.Join(root, filepath.FromSlash(rel)), time.Time{}); sum != in.Files[k] {
			return rel
		}
	}
	return ""
}
