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
	ReviewSchema = 1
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

func (c *reviewCapture) add(row ReviewCase) bool {
	c.size += len(row.Test) + len(row.Package)
	if len(c.cases) >= reviewCases || c.size > reviewBytes {
		return false
	}
	c.cases = append(c.cases, row)
	return true
}

func (x *assertionIndex) capture(key assertionKey, stamp *protocol.Stamp, action string) {
	c := x.review
	if c == nil {
		return
	}
	i, found := c.open[key]
	if action == "run" {
		if found || !c.add(ReviewCase{Package: key.pkg, Test: key.test, Stamp: stamp}) {
			x.review = nil
			return
		}
		c.open[key] = len(c.cases) - 1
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
	id, why := reviewRun(&rec.Manifest, &rec.Result, false, len(cases) != 0)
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
	b := ReviewBaseline{Schema: ReviewSchema, Identity: id, Dirty: *rec.Manifest.Dirty, Passed: rec.Result.Behaviors.Passed, Suites: rec.Result.Suites, Cases: cases}
	if !b.valid() || !b.MatchesResult(&rec.Result) {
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

// MatchesResult checks the projection against the counts actually made by
// the run. Only streamed runs count suite wrappers and intermediate tests.
func (b *ReviewBaseline) MatchesResult(r *protocol.RunResult) bool {
	if r.Behaviors == nil || b.Passed != r.Behaviors.Passed || !slices.Equal(b.Suites, r.Suites) {
		return false
	}
	skipped, counted := 0, 0
	for i := range b.Cases {
		if b.Cases[i].Skipped {
			skipped++
		} else if b.Cases[i].Assertions != nil {
			counted++
		}
	}
	if r.Tests == nil {
		return counted == r.Behaviors.Passed && skipped == r.Behaviors.Skipped
	}
	return len(b.Cases) == r.Tests.Passed+r.Tests.Skipped && skipped == r.Tests.Skipped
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
	seen := make(map[assertionKey]bool, len(b.Cases))
	for i := range b.Cases {
		c := &b.Cases[i]
		k := assertionKey{c.Package, c.Test, 1}
		var stamp protocol.Stamp
		if c.Stamp != nil {
			stamp = *c.Stamp
			if stamp.Instance < 0 || stamp.Instance > reviewCases || stamp.Repeat < 0 || !strings.HasSuffix(c.Test, stamp.Subtest) {
				return false
			}
			k.instance = max(1, c.Stamp.Instance)
		}
		if seen[k] || c.Test == "" || c.Package == "" || c.Assertions != nil && *c.Assertions < 0 {
			return false
		}
		// The parent must have started first. Do not let a malformed path
		// synthesize an arbitrary chain of placeholders in the tree builder.
		pl := protocol.PlacementFromStamp(c.Test, stamp)
		if pl.Parent != "" && !seen[assertionKey{c.Package, pl.Parent, k.instance}] {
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
	return readReview(path, "")
}

func reviewDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ReadKeptReview also rejects a valid file swapped between two runs with
// the same revision, case names and tallies but different working trees.
func ReadKeptReview(dir string, k *KeptRun) (*ReviewBaseline, error) {
	if dir == "" || k.Record.Imported || k.Record.ReviewDigest == "" || filepath.Base(k.ID) != k.ID {
		return nil, errors.New("no recorded local baseline")
	}
	return readReview(filepath.Join(dir, k.ID+".baseline"), k.Record.ReviewDigest)
}

func readReview(path, digest string) (*ReviewBaseline, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > reviewBytes {
		return nil, errors.New("invalid or oversized baseline")
	}
	f, err := os.Open(path) //nolint:gosec // G304: the selected baseline, read only
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fileInfo, err := f.Stat()
	if err != nil || !os.SameFile(info, fileInfo) {
		return nil, errors.New("invalid or oversized baseline")
	}
	data := make([]byte, info.Size()+1)
	n, err := io.ReadFull(f, data)
	if !errors.Is(err, io.ErrUnexpectedEOF) || n != len(data)-1 {
		return nil, errors.New("cannot read bounded baseline")
	}
	data = data[:n]
	if digest != "" && digest != reviewDigest(data) {
		return nil, errors.New("record and baseline disagree")
	}
	var env struct {
		SHA256 string          `json:"sha256"`
		Review json.RawMessage `json:"review"`
	}
	if json.Unmarshal(data, &env) != nil {
		return nil, errors.New("invalid baseline envelope")
	}
	if env.SHA256 != reviewDigest(env.Review) {
		return nil, errors.New("baseline checksum mismatch")
	}
	b := new(ReviewBaseline)
	decoder := json.NewDecoder(bytes.NewReader(env.Review))
	decoder.DisallowUnknownFields()
	if decoder.Decode(b) != nil || b.Schema != ReviewSchema || !b.valid() {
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
