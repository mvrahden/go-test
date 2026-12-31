package gotestrunner

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mvrahden/go-test/internal/control"
	"github.com/mvrahden/go-test/internal/protocol"
)

// behaviorCount tells which test verdicts of a stream are behaviors': those
// of tests that had no tests of their own, of a test that failed while none
// of its own did, and of a fuzz target, nothing under it. Verdicts come
// child first, as go test reports them.
type behaviorCount struct {
	pkgs map[string]*behaviorSets
}

// behaviorSets are a package's tests that had tests of their own, and those
// one of whose own failed, until their own verdict.
type behaviorSets struct {
	parents, failedParents map[string]bool
	direct                 map[string]string
}

// started retains the actual parent until the verdict. A slash in a
// sibling label is not evidence that the shorter sibling has children.
func (c *behaviorCount) started(pkg, test string, stamp *protocol.Stamp) {
	if stamp == nil || stamp.Subtest == "" {
		return
	}
	s := c.sets(pkg)
	if s.direct == nil {
		s.direct = map[string]string{}
	}
	s.direct[test] = protocol.PlacementFromStamp(test, *stamp).Parent
}

func (c *behaviorCount) sets(pkg string) *behaviorSets {
	if c.pkgs == nil {
		c.pkgs = map[string]*behaviorSets{}
	}
	s := c.pkgs[pkg]
	if s == nil {
		s = &behaviorSets{parents: map[string]bool{}, failedParents: map[string]bool{}}
		c.pkgs[pkg] = s
	}
	return s
}

// counts books the verdict action of test in pkg and reports whether it is
// a behavior's.
func (c *behaviorCount) counts(pkg, test, action string) bool {
	if fuzz, under := fuzzTarget(test); fuzz {
		return !under
	}
	s := c.sets(pkg)
	counted := !s.parents[test] || action == "fail" && !s.failedParents[test]
	mark := func(parent string) {
		s.parents[parent] = true
		if action == "fail" {
			s.failedParents[parent] = true
		}
	}
	if parent, ok := s.direct[test]; ok {
		delete(s.direct, test)
		if parent != "" {
			mark(parent)
		}
	} else {
		// Old streams may contain verdicts alone.
		for i := strings.IndexByte(test, '/'); i > 0; i = nextSlash(test, i) {
			mark(test[:i])
		}
	}
	// A name run again under -count starts clean.
	delete(s.parents, test)
	delete(s.failedParents, test)
	return counted
}

// fuzzTarget says whether test's top-level name is one go test takes for a
// fuzz function, and whether test runs under it.
func fuzzTarget(test string) (fuzz, under bool) {
	top, _, under := strings.Cut(test, "/")
	rest, ok := strings.CutPrefix(top, protocol.PrefixFuzz)
	r, _ := utf8.DecodeRuneInString(rest)
	return ok && (rest == "" || !unicode.IsLower(r)), under
}

func nextSlash(s string, i int) int {
	if j := strings.IndexByte(s[i+1:], '/'); j >= 0 {
		return i + 1 + j
	}
	return -1
}

// packageDone forgets pkg's tests once its own verdict came.
func (c *behaviorCount) packageDone(pkg string) {
	delete(c.pkgs, pkg)
}

// textLeaves is what a text run's suite process reported of its leaves.
type textLeaves struct {
	// leaves are the leaves that reported a count, one that panicked
	// marked failed.
	leaves []protocol.LeafCount
	// skipped are the leaves reported skipped.
	skipped []string
	// failed counts the --- FAIL lines of stdout no leaf's line accounts for.
	failed map[string]int
}

// readTextLeaves reads the protocol.LeafCount lines a text run's process
// wrote, one per leaf that ended; a line cut short by the process's end is
// no count, nor is a test of a fuzz target, which its ending counts. A leaf that panicked reported before testing failed it, so a
// failure its stdout names and no line marks is the leaf's last run.
func readTextLeaves(data, stdout []byte, review *textReview) textLeaves {
	t := textLeaves{failed: textFailedNames(stdout)}
	maps.DeleteFunc(t.failed, func(name string, _ int) bool { return inFuzz(name) })
	for line := range bytes.Lines(data) {
		var lc protocol.LeafCount
		if !bytes.HasSuffix(line, []byte("\n")) || json.Unmarshal(line, &lc) != nil || inFuzz(lc.Test+lc.Skipped) {
			if review != nil {
				review.capture = nil
			}
			continue
		}
		if review != nil && review.capture != nil && !review.observe(&lc) {
			review.capture = nil
		}
		if lc.Test == "" {
			if lc.Skipped != "" {
				t.skipped = append(t.skipped, lc.Skipped)
			}
			continue
		}
		if lc.Failed {
			t.failed[lc.Test]--
		}
		t.leaves = append(t.leaves, lc)
	}
	for i := len(t.leaves) - 1; i >= 0; i-- {
		if lc := &t.leaves[i]; !lc.Failed && t.failed[lc.Test] > 0 {
			lc.Failed = true
			t.failed[lc.Test]--
		}
	}
	return t
}

// behaviors counts the behaviors of r, the process t was read from: each
// leaf, each test its stdout names failed with no failed test under it,
// and each function it reported with no test reported under it, a fuzz
// target always, by how it ended.
func (t *textLeaves) behaviors(r *SuiteResult) protocol.Tally {
	var b protocol.Tally
	failed := map[string]bool{}
	for _, lc := range t.leaves {
		if lc.Failed {
			b.Failed++
			failed[lc.Test] = true
		} else {
			b.Passed++
		}
	}
	b.Skipped += len(t.skipped)
	for name, n := range t.failed {
		if n > 0 {
			failed[name] = true
		}
	}
	for name, n := range t.failed {
		if n > 0 && !holdsUnder(failed, name) {
			b.Failed += n
		}
	}
	for _, name := range append([]string{r.Target.SuiteName}, r.Target.FuzzFuncs...) {
		if t.reports(name) {
			continue
		}
		id := control.FuncID(name)
		for _, l := range r.Ended {
			if l.Func == id {
				if action := endedAction(l.Ended); action != "pass" || inFuzz(name) {
					b.Add(action)
				}
			}
		}
	}
	return b
}

// reports says whether t holds a line or a failure of name or a test under it.
func (t *textLeaves) reports(name string) bool {
	under := func(test string) bool { return test == name || strings.HasPrefix(test, name+"/") }
	for _, lc := range t.leaves {
		if under(lc.Test) {
			return true
		}
	}
	for _, s := range t.skipped {
		if under(s) {
			return true
		}
	}
	for f, n := range t.failed {
		if n > 0 && under(f) {
			return true
		}
	}
	return false
}

// inFuzz says whether test is a fuzz target or runs under one.
func inFuzz(test string) bool {
	fuzz, _ := fuzzTarget(test)
	return fuzz
}

// holdsUnder says whether names holds a test under name.
func holdsUnder(names map[string]bool, name string) bool {
	for n := range names {
		if strings.HasPrefix(n, name+"/") {
			return true
		}
	}
	return false
}

// endedAction is the verdict of a done line's ending.
func endedAction(e control.Ending) string {
	switch e {
	case control.EndedOK:
		return "pass"
	case control.EndedFailed:
		return "fail"
	case control.EndedSkipped:
		return "skip"
	}
	return ""
}

// skipsSince is the hello version from which a suite process's counts file
// names its skipped leaves.
const skipsSince = 3

// countBehaviors books the behaviors of r, a text run's suite, read from
// t. A run one of whose processes reports no skipped leaf counts none.
func (c *OutputCollector) countBehaviors(r *SuiteResult, t *textLeaves) {
	if r.Target.SuiteName == "" {
		return
	}
	if c.behaviors == nil {
		c.behaviors = &protocol.Tally{}
	}
	switch {
	case r.booked != "":
		c.behaviors.Add(r.booked)
	case r.Target.Bench || c.list || r.Hello < skipsSince:
		c.noBehaviors = true
	default:
		t.leaves = slices.DeleteFunc(t.leaves, func(l protocol.LeafCount) bool {
			if l.Failed {
				c.verify.observe(l.Test, "fail")
				return false
			}
			if c.verify.traversal(l.Test) {
				return true
			}
			c.verify.observe(l.Test, "pass")
			return false
		})
		for _, test := range t.skipped {
			c.verify.observe(test, "skip")
		}
		b := t.behaviors(r)
		c.behaviors.Passed += b.Passed
		c.behaviors.Failed += b.Failed
		c.behaviors.Skipped += b.Skipped
	}
}
