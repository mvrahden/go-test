package gotestrunner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/mvrahden/go-test/internal/protocol"
)

// assertionIndex keeps, from the JSON stream written through it, the leaves
// whose runtime reported how many assertions they made, and those of them
// that passed with none and declared no other means. A leaf no attribute
// was reported for is unknown, never vacuous.
type assertionIndex struct {
	review  *reviewCapture
	partial []byte
	pending map[assertionKey]*leafCount
	// counted says the stream holds a count: a runtime that reports them ran.
	counted bool
	vacuous []CensusCase
	// parents holds the tests a subtest started under: no leaf, whatever
	// they reported, as one that ran subtests through t.T().Run does.
	parents map[assertionKey]bool
}

type assertionKey struct {
	pkg, test string
	instance  int
}

// leafCount is what a leaf's attributes said before its verdict came.
type leafCount struct {
	n         int
	known, by bool
}

var (
	runMarker    = []byte(`"Action":"run"`)
	attrMarker   = []byte(`"Action":"attr"`)
	resultMarker = [][]byte{[]byte(`"Action":"pass"`), []byte(`"Action":"fail"`), []byte(`"Action":"skip"`)}
)

func (x *assertionIndex) Write(p []byte) (int, error) {
	x.partial = append(x.partial, p...)
	for {
		i := bytes.IndexByte(x.partial, '\n')
		if i < 0 {
			break
		}
		x.observe(x.partial[:i])
		x.partial = x.partial[i+1:]
	}
	return len(p), nil
}

func (x *assertionIndex) observe(line []byte) {
	attr, run := bytes.Contains(line, attrMarker), bytes.Contains(line, runMarker)
	if !attr && !run && (len(x.pending) == 0 && x.review == nil || !containsAny(line, resultMarker)) {
		return
	}
	var ev struct {
		Action, Package, Test, Key, Value string
		Gotest                            *protocol.Stamp
		Traversal                         bool
	}
	if json.Unmarshal(line, &ev) != nil || ev.Test == "" {
		return
	}
	key := assertionKey{ev.Package, ev.Test, 1}
	if ev.Gotest != nil && ev.Gotest.Instance > 1 {
		key.instance = ev.Gotest.Instance
	}
	switch ev.Action {
	case "run":
		x.started(key, ev.Gotest)
		x.capture(key, ev.Gotest, ev.Action)
	case "attr":
		x.attr(key, ev.Key, ev.Value)
	case "pass", "fail", "skip":
		x.capture(key, ev.Gotest, ev.Action)
		if ev.Traversal {
			delete(x.pending, key)
			return
		}
		x.verdict(key, ev.Action)
	}
}

// started marks every test above key's as a parent.
func (x *assertionIndex) started(key assertionKey, stamp *protocol.Stamp) {
	if stamp != nil && stamp.Subtest != "" {
		if parent := protocol.PlacementFromStamp(key.test, *stamp).Parent; parent != "" {
			if x.parents == nil {
				x.parents = map[assertionKey]bool{}
			}
			x.parents[assertionKey{key.pkg, parent, key.instance}] = true
		}
		return
	}
	for i := range len(key.test) {
		if key.test[i] == '/' {
			if x.parents == nil {
				x.parents = map[assertionKey]bool{}
			}
			x.parents[assertionKey{key.pkg, key.test[:i], key.instance}] = true
		}
	}
}

// attr reads one attribute of key's test.
func (x *assertionIndex) attr(key assertionKey, name, value string) {
	c := x.pending[key]
	if c == nil {
		c = &leafCount{}
		if x.pending == nil {
			x.pending = map[assertionKey]*leafCount{}
		}
		x.pending[key] = c
	}
	switch name {
	case protocol.AttrAssertions:
		if n, err := strconv.Atoi(value); err == nil {
			c.n, c.known = n, true
			x.counted = true
		}
	case protocol.AttrAssertsBy:
		c.by = true
	}
}

// verdict judges key's test by its verdict and the attributes before it.
func (x *assertionIndex) verdict(key assertionKey, action string) {
	c := x.pending[key]
	if c == nil {
		return
	}
	delete(x.pending, key)
	if action == "pass" && c.known && c.n == 0 && !c.by && !x.parents[key] {
		x.vacuous = append(x.vacuous, CensusCase{Pkg: key.pkg, Path: key.test})
	}
}

// observeCounts judges the leaves a text run's process of pkg reported, as
// readTextLeaves reads them, and returns them.
func (x *assertionIndex) observeCounts(pkg string, data, stdout []byte) textLeaves {
	var review *textReview
	if x.review != nil {
		review = &textReview{pkg: pkg, capture: x.review, placer: protocol.NewPlacer(), groups: map[string]int64{}}
	}
	t := readTextLeaves(data, stdout, review)
	if review != nil && (review.capture == nil || len(review.groups) != 0 || !review.complete) {
		x.review = nil
	}
	for _, lc := range t.leaves {
		x.counted = true
		if lc.Assertions == 0 && !lc.AssertsBy && !lc.Failed {
			x.vacuous = append(x.vacuous, CensusCase{Pkg: pkg, Path: lc.Test})
		}
	}
	return t
}

// textFailedNames counts the --- FAIL lines of a text run's stdout by test.
func textFailedNames(stdout []byte) map[string]int {
	names := map[string]int{}
	for line := range bytes.Lines(stdout) {
		rest, ok := bytes.CutPrefix(bytes.TrimLeft(line, " \t"), []byte("--- FAIL: "))
		if at := bytes.LastIndex(rest, []byte(" (")); ok && at > 0 {
			names[string(rest[:at])]++
		}
	}
	return names
}

func containsAny(line []byte, markers [][]byte) bool {
	for _, m := range markers {
		if bytes.Contains(line, m) {
			return true
		}
	}
	return false
}

// judgeVacuous names the tests that passed without an assertion: under CI
// they fail a run that is otherwise green, with exit 1, as the focus guard
// does, and are what --failed reruns; outside CI a note says so and the code
// stands. It books the count into the run's result when any test reported
// one.
func (c *OutputCollector) judgeVacuous(ci bool, code int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	vacuous := c.assertions.vacuous
	if c.assertions.counted {
		n := len(vacuous)
		c.vacuous = &n
		c.starts.vacuity(n)
	}
	if len(vacuous) == 0 {
		return code
	}
	if !ci {
		fmt.Fprintf(c.stderr, "note: %d test(s) passed without an assertion (%s) — assert, or declare the means with t.AssertsBy(reason); --ci fails the run\n", len(vacuous), unitNames(vacuous))
		return code
	}
	fmt.Fprintf(c.stderr, "\nFAIL: %d test(s) passed without an assertion — assert, or declare the means with t.AssertsBy(reason):\n", len(vacuous))
	for _, v := range vacuous {
		fmt.Fprintf(c.stderr, "  %s %s\n", v.Pkg, v.Path)
	}
	c.vacuousFailed = vacuous
	return max(code, 1)
}

// dropCountLines drops from a text run's verbose output the lines testing
// prints for the attributes gotest reports, one per leaf.
func dropCountLines(out []byte) []byte {
	if !bytes.Contains(out, attrLineMark) {
		return out
	}
	var kept []byte
	for line := range bytes.Lines(out) {
		if rest, ok := bytes.CutPrefix(bytes.TrimLeft(line, " "), attrLineMark); ok {
			if _, attr, _ := bytes.Cut(rest, []byte(" ")); bytes.HasPrefix(attr, []byte("gotest.")) {
				continue
			}
		}
		kept = append(kept, line...)
	}
	return kept
}

var attrLineMark = []byte("=== ATTR  ")
