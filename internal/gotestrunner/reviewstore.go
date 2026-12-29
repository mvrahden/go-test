package gotestrunner

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mvrahden/go-test/internal/protocol"
)

// Keep the same upper bound on a file we consume as on one we create.
// The count bound also limits the size of the tree reconstructed at audit.
const (
	reviewSchema = 1
	reviewBytes  = 8 << 20
	reviewCases  = 50000
	historyBytes = 32 << 20
)

// ReviewCase holds only what the runtime comparison needs. Order is the
// order of starts, including the instances of same-named suite wrappers.
type ReviewCase struct {
	Package    string          `json:"p"`
	Test       string          `json:"t"`
	Stamp      *protocol.Stamp `json:"s,omitempty"`
	Skipped    bool            `json:"skip,omitempty"`
	Assertions *int            `json:"n,omitempty"`
}

type reviewCapture struct {
	open  map[assertionKey]int
	cases []ReviewCase
	size  int
}

func (x *assertionIndex) capture(key assertionKey, stamp *protocol.Stamp, action string) {
	c := x.review
	if c == nil {
		return
	}
	i, found := c.open[key]
	if action == "run" {
		c.size += len(key.test) + len(key.pkg)
		if found || len(c.cases) >= reviewCases || c.size > reviewBytes {
			x.review = nil
			return
		}
		c.open[key] = len(c.cases)
		c.cases = append(c.cases, ReviewCase{Package: key.pkg, Test: key.test, Stamp: stamp})
		return
	}
	if !found || action == "fail" {
		x.review = nil
		return
	}
	delete(c.open, key)
	c.cases[i].Skipped = action == "skip"
	if count := x.pending[key]; count != nil && count.known {
		c.cases[i].Assertions = &count.n
	}
}

// ReviewBaseline is separate from replayable streams and from verdict
// reuse. It cannot supply observations, output or executable arguments.
type ReviewBaseline struct {
	Schema   int                   `json:"schema"`
	Identity ReviewIdentity        `json:"identity"`
	Dirty    bool                  `json:"dirty"`
	Passed   int                   `json:"passed"`
	Suites   []protocol.SuiteScope `json:"suites"`
	Cases    []ReviewCase          `json:"cases"`
}

// EncodeReview binds the projection to the completed run, never a merged
// last.json. Hash the exact payload so truncated or edited files fail closed.
func EncodeReview(rec *protocol.RunRecord, cases []ReviewCase) ([]byte, error) {
	id, why := ReviewRun(&rec.Manifest, &rec.Result, false)
	if why != "" {
		return nil, errors.New(why)
	}
	if rec.Imported || len(rec.Failed) != 0 {
		return nil, errors.New("not a successful local run")
	}
	for i := range rec.Packages {
		p := &rec.Packages[i]
		if p.Narrowed {
			return nil, errors.New("partial package selection")
		}
	}
	r := rec.Result.Tests
	b := ReviewBaseline{Schema: reviewSchema, Identity: id, Dirty: *rec.Manifest.Dirty, Passed: rec.Result.Behaviors.Passed, Suites: rec.Result.Suites, Cases: cases}
	if !b.valid() || len(cases) != r.Passed+r.Skipped || countSkipped(cases) != r.Skipped {
		return nil, errors.New("incomplete or oversized case history")
	}
	payload, err := json.Marshal(&b)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(payload)
	data := append([]byte(`{"sha256":"`+hex.EncodeToString(sum[:])+`","review":`), payload...)
	data = append(data, '}', '\n')
	if len(data) > reviewBytes {
		return nil, errors.New("baseline exceeds 8 MiB")
	}
	return data, nil
}

func countSkipped(cases []ReviewCase) int {
	n := 0
	for i := range cases {
		if cases[i].Skipped {
			n++
		}
	}
	return n
}

func (b *ReviewBaseline) valid() bool {
	id := &b.Identity
	if !fullRevision(id.Commit) || id.GoVersion == "" || id.Version == "" || len(id.BuildContext) != 64 || len(id.Flags) != 64 ||
		len(b.Cases) == 0 || len(b.Cases) > reviewCases || b.Passed < 0 || b.Passed > len(b.Cases) || len(b.Suites) == 0 {
		return false
	}
	pkgs := map[string]bool{}
	scopes := map[[2]string]bool{}
	for _, s := range b.Suites {
		k := [2]string{s.Package, s.Test}
		if s.Status != protocol.ScopeComplete || s.Package == "" || s.Test == "" || s.Reason != "" || scopes[k] {
			return false
		}
		scopes[k] = true
		pkgs[s.Package] = true
	}
	if len(pkgs) != len(id.Packages) || !slices.IsSorted(id.Packages) {
		return false
	}
	for _, p := range id.Packages {
		if !pkgs[p] {
			return false
		}
		delete(pkgs, p)
	}
	seen := map[assertionKey]bool{}
	for i := range b.Cases {
		c := &b.Cases[i]
		k := assertionKey{c.Package, c.Test, 1}
		if c.Stamp != nil {
			if c.Stamp.Instance < 0 || c.Stamp.Instance > reviewCases || c.Stamp.Repeat < 0 || !strings.HasSuffix(c.Test, c.Stamp.Subtest) {
				return false
			}
			k.instance = max(1, c.Stamp.Instance)
		}
		if seen[k] || c.Test == "" || c.Package == "" || c.Assertions != nil && *c.Assertions < 0 {
			return false
		}
		seen[k] = true
	}
	for k := range scopes {
		if !seen[assertionKey{k[0], k[1], 1}] {
			return false
		}
	}
	return true
}

func ReadReview(path string) (*ReviewBaseline, error) {
	f, err := os.Open(path) //nolint:gosec // G304: the selected baseline, read only
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > reviewBytes {
		return nil, errors.New("invalid or oversized baseline")
	}
	data, err := io.ReadAll(io.LimitReader(f, reviewBytes+1))
	if err != nil || len(data) > reviewBytes {
		return nil, errors.New("cannot read bounded baseline")
	}
	var env struct {
		SHA256 string          `json:"sha256"`
		Review json.RawMessage `json:"review"`
	}
	if json.Unmarshal(data, &env) != nil {
		return nil, errors.New("invalid baseline envelope")
	}
	sum := sha256.Sum256(env.Review)
	if env.SHA256 != hex.EncodeToString(sum[:]) {
		return nil, errors.New("baseline checksum mismatch")
	}
	b := new(ReviewBaseline)
	decoder := json.NewDecoder(bytes.NewReader(env.Review))
	decoder.DisallowUnknownFields()
	if decoder.Decode(b) != nil || b.Schema != reviewSchema || !b.valid() {
		return nil, errors.New("unsupported or invalid baseline")
	}
	return b, nil
}

// ExportReview refuses to replace an existing file or follow a symlink.
func ExportReview(path string, rec *protocol.RunRecord, data []byte) error {
	if rec.Manifest.Dirty == nil || *rec.Manifest.Dirty || len(data) == 0 {
		return errors.New("export requires a clean checkout and a complete run")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // G304: explicit export destination
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("writing baseline: %w", err)
	}
	return nil
}

// Run pruning and baseline pruning share the writer lock. Dropping a
// projection never drops a record or changes the retention of its stream.
func pruneReviews(dir string) {
	entries, _ := os.ReadDir(dir)
	remaining := int64(historyBytes)
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		id, ok := strings.CutSuffix(e.Name(), ".baseline")
		if !ok || e.IsDir() {
			continue
		}
		info, err := e.Info()
		_, missing := os.Stat(filepath.Join(dir, id+".json"))
		if err != nil || missing != nil || info.Size() > remaining || info.Size() > reviewBytes {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		} else {
			remaining -= info.Size()
		}
	}
}
