package gotestaudit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/internal/protocol"
)

// RuntimeComparison reports observed differences between two runs. It is
// independent of the source findings and has no audit policy class.
type RuntimeComparison struct {
	Reason         string               `json:"reason,omitempty"`
	BaseStream     *int                 `json:"baseStream,omitempty"`
	HeadStream     *int                 `json:"headStream,omitempty"`
	Compared       int                  `json:"compared"`
	BaselinePassed int                  `json:"baselinePassed"`
	HeadPassed     int                  `json:"headPassed"`
	Declines       []AssertionDecline   `json:"declines,omitempty"`
	Rows           []RuntimeRows        `json:"rows,omitempty"`
	Moves          []RuntimeMove        `json:"moves,omitempty"`
	Unavailable    []RuntimeUnavailable `json:"unavailable,omitempty"`
}

// RuntimeCase identifies a case using the levels testing reported. Variant
// identity is separate because a test in each test package can share a name.
type RuntimeCase struct {
	Package  string    `json:"package"`
	External bool      `json:"external"`
	Path     []string  `json:"path"`
	Location *Location `json:"location,omitempty"`
	Selector
	Rerun string `json:"rerun,omitempty"`
}

// AssertionDecline is an observed count change for one passing leaf.
type AssertionDecline struct {
	RuntimeCase
	Base         int    `json:"base"`
	Head         int    `json:"head"`
	HelperReview string `json:"helperReview,omitempty"`
}

// RuntimeRows holds the observed row differences within a suite method.
type RuntimeRows struct {
	Method  RuntimeCase   `json:"method"`
	Missing []RuntimeCase `json:"missing,omitempty"`
	New     []RuntimeCase `json:"new,omitempty"`
}

// RuntimeMove is a pair of executed paths whose source confirms a move.
type RuntimeMove struct {
	Base RuntimeCase `json:"base"`
	Head RuntimeCase `json:"head"`
}

// RuntimeUnavailable explains why a particular suite, method or leaf
// could not contribute a comparison.
type RuntimeUnavailable struct {
	RuntimeCase
	Side   string `json:"side,omitempty"`
	Reason string `json:"reason"`
}

type runtimeSourceMove struct{ base, head RuntimeCase }

func sourceRuntimeCase(n *node) RuntimeCase {
	suite := n
	for suite.parent != nil {
		suite = suite.parent
	}
	return newRuntimeCase(n.pkg, suite.suite.External, n.names, &n.loc, nil)
}

func newRuntimeCase(pkg string, external bool, path []string, loc *Location, build []string) RuntimeCase {
	levels := strings.Split(strings.Join(path, "/"), "/")
	c := RuntimeCase{Package: pkg, External: external, Path: path, Selector: selectorOf(levels, true)}
	if loc != nil && loc.File != "" {
		c.Location = loc
	}
	c.Rerun = runtimeRerun(pkg, c.Run, build)
	return c
}

func runtimeRerun(pkg, run string, build []string) string {
	var command strings.Builder
	command.WriteString("go tool gotest")
	for _, f := range build {
		name, _, _ := strings.Cut(f, "=")
		switch name {
		case "-tags", "-race", "-msan", "-asan", "-trimpath", "-short":
			command.WriteString(" " + quoteRuntimeArgument(f))
		}
	}
	command.WriteString(" " + quoteRuntimeArgument(pkg) + " -run " + quoteRuntimeArgument(run))
	return command.String()
}

func quoteRuntimeArgument(word string) string {
	return "'" + strings.ReplaceAll(word, "'", "'\\''") + "'"
}

type runtimeSuiteKey struct {
	pkg, test string
	external  bool
}

type runtimeSuite struct {
	RuntimeCase
	observed bool
	reason   string
	methods  map[string]*runtimeMethod
}

type runtimeMethod struct {
	RuntimeCase
	node      *gotestspec.Node
	leaves    map[string]runtimeLeaf
	problems  []RuntimeUnavailable
	uncertain bool
}

type runtimeLeaf struct {
	RuntimeCase
	count *int
}

type runtimeSide struct {
	tree   *streamTree
	scopes map[string]protocol.SuiteScope
	suites map[runtimeSuiteKey]*runtimeSuite
	build  []string
	passed int
}

func compareRuntime(d *Document, base, head *Record, bases, heads []streamTree, baseAt, headAt []int) *RuntimeComparison {
	r := &RuntimeComparison{}
	switch {
	case len(bases) == 0:
		r.Reason = "no base stream was supplied"
	case len(heads) == 0:
		r.Reason = "no head stream was supplied"
	case len(bases) != 1 || len(heads) != 1:
		r.Reason = "more than one stream was supplied on a side"
	}
	if r.Reason != "" {
		return r
	}
	r.BaseStream, r.HeadStream = &baseAt[0], &headAt[0]

	b, reason := runtimeRun(&bases[0], &d.Base)
	if reason != "" {
		r.Reason = "base: " + reason
		return r
	}
	h, reason := runtimeRun(&heads[0], &d.Head)
	if reason != "" {
		r.Reason = "head: " + reason
		return r
	}
	if b.tree.stream.Run.Version != h.tree.stream.Run.Version {
		r.Reason = "the runs used different gotest versions"
		return r
	}
	if b.tree.stream.Run.GoVersion != h.tree.stream.Run.GoVersion || !slices.Equal(b.build, h.build) {
		r.Reason = "the runs used different Go versions or build flags"
		return r
	}
	if b.tree.stream.Run.BuildContext != h.tree.stream.Run.BuildContext {
		r.Reason = "the runs used different build environments"
		return r
	}
	if gotestrunner.ShortMode(b.tree.stream.Run.Args) != gotestrunner.ShortMode(h.tree.stream.Run.Args) {
		r.Reason = "the runs used different -short settings"
		return r
	}
	return compareSides(d, base, head, b, h, r)
}

func compareSides(d *Document, base, head *Record, b, h runtimeSide, r *RuntimeComparison) *RuntimeComparison {
	b.index(base, SideBase)
	h.index(head, SideHead)
	r.BaselinePassed, r.HeadPassed = b.passed, h.passed
	r.Moves = sourceMoves(d.runtimeMoves, b, h)
	moved := map[runtimeCaseKey]bool{}
	for i := range r.Moves {
		move := &r.Moves[i]
		moved[keyOfRuntimeCase(&move.Base)] = true
		moved[keyOfRuntimeCase(&move.Head)] = true
	}
	r.compareSuites(b, h, moved)
	sortRuntime(r)
	return r
}

func runtimeRun(st *streamTree, side *Side) (runtimeSide, string) {
	out := runtimeSide{tree: st, scopes: map[string]protocol.SuiteScope{}}
	run := st.stream.Run
	if run == nil {
		return out, "the stream has no run manifest"
	}
	if run.ExitCode == nil {
		return out, "the run did not finish"
	}
	if *run.ExitCode == stoppedExit {
		return out, "the run was interrupted before completion"
	}
	if *run.ExitCode != 0 {
		return out, fmt.Sprintf("the run exited %d", *run.ExitCode)
	}
	if !st.ran && run.Commit != "" && side.Commit != "" && !sameCommit(run.Commit, side.Commit) {
		return out, st.byCommit.stale
	}
	if !st.stream.Current && len(st.fresh) == 0 {
		return out, st.stream.Stale
	}
	if run.GoVersion == "" {
		return out, "the run did not record its Go version"
	}
	if gotestrunner.ExtractCountValue(run.Args) > 1 {
		return out, "the run repeated tests with -count"
	}
	manifest, result, why := runtimeManifest(st.events)
	if why != "" {
		return out, why
	}
	if result.Suites == nil {
		return out, "the stream did not record suite scope"
	}
	if manifest.BuildContext == "" {
		return out, "the stream did not record its build environment"
	}
	if result.Behaviors != nil {
		out.passed = result.Behaviors.Passed
	}
	for i := range result.Suites {
		s := result.Suites[i]
		key := pathKey(s.Package, []string{s.Test})
		if _, ok := out.scopes[key]; ok {
			return out, "the stream recorded multiple scopes for a suite"
		}
		out.scopes[key] = s
	}
	out.build = manifest.Build
	return out, ""
}

// runtimeManifest verifies the stream has one complete run. The tally also
// detects a fragment that retains the manifest and the closing event.
func runtimeManifest(events []gotestspec.TestEvent) (*protocol.Manifest, *protocol.RunResult, string) {
	var starts, ends int
	var tally protocol.Tally
	for i := range events {
		e := &events[i]
		if e.Package == protocol.RunPackage && e.RunLevel {
			if e.Manifest != nil {
				starts++
			}
			if e.Result != nil {
				ends++
			}
		} else if e.Test != "" {
			tally.Add(string(e.Action))
		}
	}
	first, last := &events[0], &events[len(events)-1]
	if starts != 1 || ends != 1 || !first.RunLevel || first.Package != protocol.RunPackage || first.Manifest == nil ||
		!last.RunLevel || last.Package != protocol.RunPackage || last.Result == nil {
		return nil, nil, "the stream does not contain exactly one complete run"
	}
	if last.Result.Tests != nil && tally != *last.Result.Tests {
		return nil, nil, "the stream's test events do not match its closing tally"
	}
	return first.Manifest, last.Result, ""
}

func (s *runtimeSide) index(record *Record, side string) {
	if gotestrunner.ShortMode(s.tree.stream.Run.Args) {
		s.build = append(slices.Clip(s.build), "-short")
	}
	s.suites = map[runtimeSuiteKey]*runtimeSuite{}
	for i := range record.Packages {
		pkg := &record.Packages[i]
		stream := s.tree.pkgs[pkg.Path]
		declared := map[string]int{}
		reported := map[string][]*gotestspec.Node{}
		for j := range pkg.Suites {
			declared["Test"+pkg.Suites[j].Name]++
		}
		if stream != nil {
			for _, n := range stream.Nodes {
				reported[n.Name] = append(reported[n.Name], n)
			}
		}
		for j := range pkg.Suites {
			def := &pkg.Suites[j]
			test := "Test" + def.Name
			scope, observed := s.scopes[pathKey(pkg.Path, []string{test})]
			nodes := reported[test]
			suite := &runtimeSuite{RuntimeCase: newRuntimeCase(pkg.Path, def.External, []string{test}, &def.Location, s.build),
				observed: observed || len(nodes) > 0}
			key := runtimeSuiteKey{pkg.Path, test, def.External}
			s.suites[key] = suite
			top := selectRuntimeSuite(nodes, declared[test], def.External)
			suite.reason = s.suiteReason(pkg.Path, stream, scope, nodes, top)
			if suite.reason == "" {
				suite.indexMethods(top, def, side, s.build)
			}
		}
	}
}

func selectRuntimeSuite(nodes []*gotestspec.Node, declarations int, external bool) *gotestspec.Node {
	if len(nodes) != declarations {
		return nil
	}
	for _, n := range nodes {
		if n.Runs > 1 {
			return nil
		}
	}
	switch declarations {
	case 1:
		return nodes[0]
	case 2:
		if nodes[0].External != nodes[1].External {
			for _, n := range nodes {
				if n.External == external {
					return n
				}
			}
		}
	}
	return nil
}

func (s *runtimeSide) suiteReason(pkg string, stream *gotestspec.Package, scope protocol.SuiteScope, nodes []*gotestspec.Node, top *gotestspec.Node) string {
	switch {
	case !s.tree.current(pkg):
		_, reason := s.tree.currentFor(pkg)
		return reason
	case scope.Status == "" && len(nodes) == 0:
		return "the suite was outside the run selection"
	case scope.Status == "":
		return "the suite's selection and completion are unknown"
	case scope.Status != protocol.ScopeComplete:
		if scope.Reason != "" {
			return scope.Status + ": " + scope.Reason
		}
		return scope.Status
	case top == nil && len(nodes) > 0:
		return "the suite's run or test variant is ambiguous"
	case top == nil || stream.Status != gotestspec.StatusPass || top.Status != gotestspec.StatusPass:
		return "the stream has no completed passing verdict for the suite"
	default:
		return ""
	}
}

func (s *runtimeSuite) indexMethods(top *gotestspec.Node, def *Suite, side string, build []string) {
	s.methods = map[string]*runtimeMethod{}
	for i := range def.Methods {
		method := &def.Methods[i]
		if method.Kind != KindTest {
			continue
		}
		var runtime *gotestspec.Node
		for _, child := range top.Children {
			if child.Name == method.Name {
				if runtime != nil {
					runtime = nil
					break
				}
				runtime = child
			}
		}
		name := method.Name
		if runtime != nil {
			name = ownLevel(runtime)
		}
		c := newRuntimeCase(s.Package, s.External, []string{ownLevel(top), name}, &method.Location, build)
		m := &runtimeMethod{RuntimeCase: c, node: runtime, leaves: map[string]runtimeLeaf{}}
		switch {
		case runtime == nil && !method.Excluded:
			m.unavailable(&c, side, "the method has no unique execution in the stream")
		case runtime != nil:
			m.walk(runtime, c.Path, method.Children, &method.Location, side, build)
		}
		s.methods[name] = m
	}
}

func (m *runtimeMethod) unavailable(c *RuntimeCase, side, reason string) {
	m.uncertain = true
	m.problems = append(m.problems, RuntimeUnavailable{RuntimeCase: *c, Side: side, Reason: reason})
}

func (m *runtimeMethod) walk(n *gotestspec.Node, path []string, children []Behavior, loc *Location, side string, build []string) {
	c := newRuntimeCase(m.Package, m.External, path, loc, build)
	switch n.Status {
	case gotestspec.StatusSkip:
		reason := "skipped"
		if n.SkipReason != "" {
			reason += ": " + n.SkipReason
		}
		m.unavailable(&c, side, reason)
	case gotestspec.StatusPass:
		if len(n.Children) == 0 {
			m.leaves[strings.Join(path, "\x00")] = runtimeLeaf{RuntimeCase: c, count: n.Assertions}
			return
		}
		m.walkChildren(n.Children, path, children, loc, side, build)
	default:
		m.unavailable(&c, side, "the case did not complete successfully")
	}
}

func (m *runtimeMethod) walkChildren(nodes []*gotestspec.Node, path []string, source []Behavior, loc *Location, side string, build []string) {
	names := map[string]int{}
	for _, n := range nodes {
		names[n.Name]++
	}
	for _, n := range nodes {
		childPath := append(slices.Clip(path), ownLevel(n))
		if names[n.Name] > 1 {
			c := newRuntimeCase(m.Package, m.External, childPath, loc, build)
			m.unavailable(&c, side, "the case name has multiple executions")
			continue
		}
		kids, childLoc := runtimeSourceChild(source, ownLevel(n), loc)
		m.walk(n, childPath, kids, childLoc, side, build)
	}
}

func runtimeSourceChild(children []Behavior, name string, fallback *Location) ([]Behavior, *Location) {
	for i := range children {
		b := &children[i]
		if b.Name == name {
			return b.Children, &b.Location
		}
	}
	return nil, fallback
}
