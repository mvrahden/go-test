package gotest

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mvrahden/go-test/internal/protocol"
)

// census counts the assertions one test makes. A test that opens a subtest
// is no leaf, and its count is not reported.
type census struct {
	n        atomic.Int64
	children atomic.Int64
	exposed  atomic.Bool
	void     atomic.Bool            // the test's body panicked: no count
	by       atomic.Pointer[string] // the reason AssertsBy declared
}

var (
	// censuses holds the census of every running test that has one, by its
	// *testing.T, so each T wrapping that test counts into it.
	censuses sync.Map
	// openCensuses is how many are held: none, and a lookup costs a load.
	openCensuses atomic.Int64
)

// openCensus counts the assertions of tt until it ends, then reports them
// as tt's attributes unless tt opened a subtest, was skipped or was voided.
// A skipped leaf is reported to the counts file alone. by is the reason the
// test above declared, nil for none.
func openCensus(tt *testing.T, by *string) *census {
	c := &census{}
	c.by.Store(by)
	censuses.Store(tt, c)
	openCensuses.Add(1)
	tt.Cleanup(func() {
		censuses.Delete(tt)
		openCensuses.Add(-1)
		if children := c.children.Load(); children > 0 {
			// A group with no selected children looks like a successful leaf
			// to test2json. Keep this role explicit in the streamed evidence.
			tt.Attr(protocol.AttrGroup, "true")
			if !c.exposed.Load() {
				closeGroup(tt, children)
			}
			return
		}
		if c.void.Load() {
			return
		}
		if tt.Skipped() {
			writeLine(tt, &protocol.LeafCount{Skipped: tt.Name()})
			return
		}
		// testing marks a native Run even when the matcher rejects
		// every child. Retain the raw assertion count for stream readers,
		// but identify the parent so CI never judges it as a passing leaf.
		if ranSubtests(tt) {
			tt.Attr(protocol.AttrGroup, "true")
		} else if exactNames != nil && subtestsField != nil {
			tt.Attr(protocol.AttrExactLeaf, "true")
		}
		by, n := c.by.Load(), c.n.Load()
		if by != nil {
			tt.Attr(protocol.AttrAssertsBy, *by)
		}
		tt.Attr(protocol.AttrAssertions, strconv.FormatInt(n, 10))
		writeCount(tt, n, by != nil)
	})
	return c
}

// countsFile is the file a text run asked for each leaf's count in; nil when
// none was asked for. Where testing's record of subtests cannot be read, a
// test that ran one through t.T().Run reads as a leaf.
var (
	countsFile = openCountsFile()
	countsMu   sync.Mutex
)

func openCountsFile() *os.File {
	path, ok := os.LookupEnv(protocol.EnvAssertionsFile)
	_ = os.Unsetenv(protocol.EnvAssertionsFile) // the test's own children are not this run's
	if !ok || path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0) //nolint:gosec // G304: the file the runner created
	if err != nil {
		return nil
	}
	return f
}

// subtestsField is the index of testing's unexported mark that a test ran a
// subtest, nil where testing has no such field.
var subtestsField = func() []int {
	f, ok := reflect.TypeFor[testing.T]().FieldByName("hasSub")
	if !ok || f.Type != reflect.TypeFor[atomic.Bool]() {
		return nil
	}
	if v, ok := f.Type.FieldByName("v"); !ok || v.Type.Kind() != reflect.Uint32 {
		return nil
	}
	return f.Index
}()

// ranSubtests reports whether tt ran a subtest through its own Run, as the
// stream's run events show it; false where testing keeps no such record.
func ranSubtests(tt *testing.T) bool {
	if subtestsField == nil {
		return false
	}
	return reflect.ValueOf(tt).Elem().FieldByIndex(subtestsField).FieldByName("v").Uint() != 0
}

// writeCount appends tt's count to countsFile.
func writeCount(tt *testing.T, n int64, by bool) {
	writeLine(tt, &protocol.LeafCount{Test: tt.Name(), Assertions: n, AssertsBy: by, Failed: tt.Failed()})
}

// writeLine appends lc, tt's line, to countsFile, written whole; a test that
// ran subtests is no leaf, and a failed write leaves the line unread.
func writeLine(tt *testing.T, lc *protocol.LeafCount) {
	if countsFile == nil || ranSubtests(tt) {
		return
	}
	appendCount(lc)
}

func appendCount(lc *protocol.LeafCount) {
	line, _ := json.Marshal(lc)
	countsMu.Lock()
	defer countsMu.Unlock()
	_, _ = countsFile.Write(append(line, '\n'))
}

// countSuite closes after parallel methods have finished. A missed method,
// a missing leaf count or a truncated file leaves an incomplete tree.
func countSuite(t *testing.T, methods int) {
	if countsFile != nil {
		appendCount(&protocol.LeafCount{Open: t.Name()})
		t.Cleanup(func() { closeGroup(t, int64(methods)) })
	}
}

func closeGroup(t *testing.T, children int64) {
	if countsFile != nil && !t.Skipped() && !t.Failed() {
		appendCount(&protocol.LeafCount{Close: t.Name(), Children: children})
	}
}

// voidCount keeps tt, a test whose body panicked, from reporting a count.
func voidCount(tt *testing.T) {
	if c := censusOf(tt); c != nil {
		c.void.Store(true)
	}
}

// censusOf is the census of tb's test; nil when it has none.
func censusOf(tb *testing.T) *census {
	if tb == nil || openCensuses.Load() == 0 {
		return nil
	}
	if c, ok := censuses.Load(tb); ok {
		return c.(*census) //nolint:forcetypeassert // only openCensus stores
	}
	return nil
}

// census is the census t counts into: the one its test had when t was made,
// else the one it has now.
func (t *T) census() *census {
	if t.c != nil {
		return t.c
	}
	return censusOf(t.t)
}

// countAssertion counts one assertion made on t. One on a poll's *R counts nothing:
// the poll counted once on its own T.
func countAssertion(t testingT) {
	var c *census
	switch v := t.(type) {
	case *T:
		c = v.census()
		if c == nil {
			observeNative(v.t)
		}
	case *testing.T:
		c = censusOf(v)
		if c == nil {
			observeNative(v)
		}
	}
	if c != nil {
		c.n.Add(1)
	}
}

// opens marks t's test as one that opens subtests: no leaf.
func (t *T) opens() {
	if c := t.census(); c != nil && c.children.Add(1) == 1 && countsFile != nil {
		appendCount(&protocol.LeafCount{Open: t.Name()})
	}
}

// AssertsBy declares that the test checks its outcome by other means than a
// gotest assertion — code given T() that fails it, a raw check, a call that
// must not panic — so a pass that made no assertion is not vacuous. reason
// says which; it is shown with the test. It holds for t's test and for the
// tests opened below it afterwards. An empty reason fails the test.
func (t *T) AssertsBy(reason string) {
	reason = strings.Join(strings.Fields(reason), " ")
	if reason == "" {
		fail(t, "AssertsBy: the reason is empty; say how the test asserts", nil)
		return
	}
	if c := t.census(); c != nil {
		c.by.Store(&reason)
		return
	}
	t.by = &reason // a T whose test counts nothing still hands it down
}

// declared is the reason t's test declared, nil for none.
func (t *T) declared() *string {
	if c := t.census(); c != nil {
		return c.by.Load()
	}
	return t.by
}
