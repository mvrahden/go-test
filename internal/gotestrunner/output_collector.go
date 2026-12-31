package gotestrunner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mvrahden/go-test/internal/protocol"
)

// OutputCollector is the mode-aware output pipeline every suite result and
// every run-level failure flows through. It is safe for concurrent use from
// multiple goroutines.
type OutputCollector struct {
	verify verification
	// observed unites, per package, what its suite processes were seen to
	// read.
	observed map[string]*protocol.ObservedInputs
	mu       sync.Mutex
	mode     RunMode
	verbose  bool
	pkgs     map[string]*pkgState
	order    []string
	flushed  int
	worst    int
	captured bytes.Buffer
	// verdicts indexes the JSON stream for the census as it is written.
	verdicts verdictIndex
	// assertions indexes the leaves' assertion counts as it is written.
	assertions assertionIndex
	// cutShort names the suites whose process the run's context ended.
	cutShort []CensusCase

	// StdlibTestsByPkg lets RecordNoSuite distinguish packages that truly
	// have no test files from packages whose tests gotest does not run
	// (stdlib tests).
	StdlibTestsByPkg map[string]int
	// bench marks a bench run, whose packages that run nothing pass as go
	// test -bench passes them: without a note.
	bench bool
	// list marks a -list run, whose passing output is the answer.
	list bool
	// holdToTests fails a suite whose binary ran no test: a text run with no
	// pattern and no -count=0 dispatches only functions gotest generated.
	holdToTests bool
	stdout      io.Writer
	stderr      io.Writer
	// starts writes the JSON stream, opening each package as go test does.
	starts *startWriter
	// gate is held by every write of the stream; the exit takes it whole.
	gate *writeGate
	// runLevel holds the packages the run booked for itself, whose events
	// carry RunLevel. It is what was booked, never a name: an import path
	// may read like one of them.
	runLevel map[string]bool
	// events receives a copy of the JSON stream; nil for none.
	events io.Writer
	// live writes a -json run's suite events as their processes write them,
	// not when each process ends.
	live bool
	// manifest opens the JSON stream and makes the run close it; nil for a
	// stream that is neither opened nor closed.
	manifest *protocol.Manifest
	// inputs is each package's input hash, "" for none; nil for no hashes.
	inputs func(pkg string) string
	// censusAside is why the census does not judge this test run beyond
	// its patterns and groups, "" when it does (see censusAside).
	censusAside string
	// mayRunNothing is whether a pattern or count of the run can leave a
	// suite's function without a method to run.
	mayRunNothing bool
	// ran are the suites and fuzz wrappers whose binary reported a result
	// in a text run, which keeps no stream for the census to read.
	ran []CensusCase
	// missing are the units the census found without a verdict; notRun is
	// their count, nil when the census did not judge the run.
	missing []CensusCase
	notRun  *int
	// uncounted are the packages of a run the census did not judge that hold a declared test without a verdict.
	uncounted map[string]bool
	// vacuous counts the tests that passed without an assertion, nil when
	// none reported a count; vacuousFailed are those --ci failed the run on.
	vacuous       *int
	vacuousFailed []CensusCase
	// oldRuntime counts the test run's suite processes whose runtime says
	// hello with version 1: it reports no function.
	oldRuntime int
	// behaviors counts a text run's behaviors as its suite processes
	// reported them, once one did; noBehaviors marks a run that cannot.
	behaviors   *protocol.Tally
	noBehaviors bool
	scopes      []protocol.SuiteScope
	partial     map[string]bool // packages with a wrapper that did not have complete scope
}

type pkgState struct {
	expected  int
	completed int
	results   []SuiteResult
	// failedBuild names the build whose failure failed this package; its
	// verdict carries the name the way go test's does.
	failedBuild string
	// fixed is the summary line of a package whose verdict needs no run:
	// one without suites, or none of whose suites run.
	fixed string
	// interrupted: a suite of the package was kept from starting by an interrupt.
	interrupted bool
}

type OutputOption func(*OutputCollector)

// WithEvents tees the JSON stream into w as it is written; nil for none.
func WithEvents(w io.Writer) OutputOption {
	return func(c *OutputCollector) { c.events = w }
}

// WithLive writes a -json run's suite events as each process writes them;
// false keeps them until the process ends.
func WithLive(on bool) OutputOption {
	return func(c *OutputCollector) { c.live = on }
}

// WithStdout sends the JSON stream to w in place of os.Stdout; nil keeps it.
func WithStdout(w io.Writer) OutputOption {
	return func(c *OutputCollector) {
		if w != nil {
			c.stdout = w
		}
	}
}

// WithInputs stamps each package's verdict with the hash inputs gives it,
// which may wait for the hashes; nil for none.
func WithInputs(inputs func(pkg string) string) OutputOption {
	return func(c *OutputCollector) { c.inputs = inputs }
}

// WithManifest opens the JSON stream with m, and has EndRun close it; nil for
// neither.
func WithManifest(m *protocol.Manifest) OutputOption {
	return func(c *OutputCollector) { c.manifest = m }
}

func NewOutputCollector(mode RunMode, verbose bool, opts ...OutputOption) *OutputCollector {
	c := &OutputCollector{
		mode:     mode,
		verbose:  verbose,
		pkgs:     map[string]*pkgState{},
		runLevel: map[string]bool{},
		stdout:   os.Stdout,
		stderr:   os.Stderr,
		gate:     &exitGate,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.gate == &exitGate {
		// A stream of an earlier run in this process is not this run's.
		liveStream.Store(nil)
	}
	if c.manifest != nil && fullRevision(c.manifest.Commit) && c.manifest.Dirty != nil {
		c.assertions.review = &reviewCapture{open: map[assertionKey]int{}}
	}
	if c.manifest != nil && mode != RunBatchText {
		// The manifest is the stream's first event.
		c.jsonTarget()
	}
	return c
}

// SetFlushOrder pre-establishes the package ordering for head-of-line text
// flushing. Call this before Register when packages may be registered in a
// non-deterministic order (e.g. streaming compilation). Packages not in the
// list that are later Register-ed are appended to the tail.
func (c *OutputCollector) SetFlushOrder(pkgs []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.order = pkgs
	for _, pkg := range pkgs {
		if _, exists := c.pkgs[pkg]; !exists {
			c.pkgs[pkg] = &pkgState{}
		}
	}
}

// Register prepares the collector for a package with count suites.
// If SetFlushOrder was called, this activates a pre-ordered entry.
// Otherwise it appends the package to the flush order.
func (c *OutputCollector) Register(pkg string, count int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, exists := c.pkgs[pkg]; exists {
		s.expected = count
		s.results = make([]SuiteResult, count)
		return
	}
	c.pkgs[pkg] = &pkgState{
		expected: count,
		results:  make([]SuiteResult, count),
	}
	c.order = append(c.order, pkg)
}

// RecordResult stores a suite result and triggers output emission.
// For RunBatchText, output is deferred until all earlier packages complete
// (head-of-line ordering). For JSON modes, test-level events are emitted
// immediately; package-level synthetic events are emitted when all suites
// for a package complete.
func (c *OutputCollector) RecordResult(pkg string, idx int, r SuiteResult) { //nolint:gocritic // hugeParam: stable API
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recordResultLocked(pkg, idx, r, r.relayed)
}

// recordResultLocked books r; census is the reading its events were written
// through already, nil for events still in r.Stdout.
func (c *OutputCollector) recordResultLocked(pkg string, idx int, r SuiteResult, census *suiteCensus) { //nolint:gocritic // hugeParam: stable API
	// A binary stopped from outside reports a status it never chose: -1 for a
	// signal on Unix, the raw termination status on Windows (0xC000013A for the
	// console interrupt that a --timeout sends). Neither is a verdict, and
	// neither survives the worst-code comparison below intact — -1 slips under
	// it and a Windows status towers over it, becoming the run's own exit code.
	// Normalize both to a failure at this choke point so every downstream
	// comparison agrees, and say what happened, because the binary's own output
	// ends mid-stream with no verdict of its own. A suite stopped by a signal
	// from outside the runner fails too, whatever its status: the methods the
	// stop skipped never ran.
	code, how := ExitStatusVerdict(r.ExitCode)
	var note string
	if name, ok := strings.CutPrefix(r.StoppedBy, "signal:"); ok {
		r.ExitCode = max(code, 1)
		note = fmt.Sprintf("gotest: suite stopped by %s from outside the runner\n", name)
	} else if how != "" {
		r.ExitCode = code
		note = fmt.Sprintf("gotest: suite binary terminated %s\n", how)
	} else if r.DeadlineCut {
		r.ExitCode = max(r.ExitCode, 1)
		note = fmt.Sprintf("gotest: --timeout expired while %s %s was running\n", pkg, r.Target.SuiteName)
	}
	var streamed bool
	if c.mode == RunBatchText && c.verify.result != nil && r.booked == "" && r.Target.SuiteName != "" {
		streamed = c.textEvidence(pkg, &r)
	}
	if c.holdToTests && r.ExitCode == 0 && r.Target.SuiteName != "" && !r.Target.Bench && ranNone(&r) {
		r.ExitCode = 2
		r.Stderr = append(r.Stderr, fmt.Sprintf("gotest: %s ran no tests: the test binary holds no such function, so the generated harness was not part of the build; rerun with --debug to inspect it\n", r.Target.SuiteName)...)
	}
	if r.Target.SuiteName != "" && !r.Target.Bench {
		note += c.judgeReport(pkg, &r)
	}
	if note != "" {
		r.Stderr = append(r.Stderr, note...)
		if c.mode != RunBatchText {
			// The stream is what -json consumers see; a note only stderr
			// carries would leave them a binary that stopped mid-stream
			// with no word why.
			_, _ = c.jsonTarget().Write(outputEvent(pkg, note))
		}
	}
	if r.ExitCode > c.worst {
		c.worst = r.ExitCode
	}
	if r.CutShort {
		name := r.Target.SuiteName
		if r.Target.Bench {
			name = protocol.PrefixBenchmark + name
			if c.mode == RunBatchText {
				name = hungBenchmark(r.Stdout, name)
			}
		}
		c.cutShort = append(c.cutShort, CensusCase{Pkg: pkg, Path: name})
	}
	s := c.pkgs[pkg]
	s.results[idx] = r
	s.completed++
	c.noteInputs(pkg, r.Inputs)

	switch c.mode {
	case RunBatchText:
		if !streamed {
			leaves := c.assertions.observeCounts(pkg, r.Counts, r.Stdout)
			c.countBehaviors(&r, &leaves)
		}
		c.flushReadyText()
	case RunStreamJSON, RunCaptureJSON:
		if census == nil {
			census = c.verdicts.suite()
			filterPackageLevelEvents(c.jsonWriterTo(census), stampBlock(r.Stdout))
		}
		census.end(r.CutShort)
		if len(r.Stderr) > 0 {
			_, _ = c.stderr.Write(r.Stderr)
		}
		if s.completed == s.expected {
			c.emitJSONPackageSummary(c.jsonWriter(), pkg, s)
		}
	}
}

// hungBenchmark is the benchmark of wrapper a bench run's text output left
// unfinished: the last method whose name line, printed before it runs, no
// result, FAIL or SKIP line followed. Without one it is the wrapper itself.
func hungBenchmark(stdout []byte, wrapper string) string {
	hung := wrapper
	for line := range strings.Lines(string(stdout)) {
		name, _, isResult := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		if !isResult {
			for _, verdict := range []string{"--- FAIL: ", "--- SKIP: "} {
				if rest, ok := strings.CutPrefix(strings.TrimLeft(name, " "), verdict); ok {
					name, isResult = rest, true
				}
			}
		} else {
			// go test names a result by its benchmark and the -cpu it ran
			// with; a method's name has no dash of its own.
			name, _, _ = strings.Cut(strings.TrimRight(name, " "), "-")
		}
		method, ok := strings.CutPrefix(name, wrapper+"/")
		if !ok || method == "" || strings.Contains(method, "/") {
			continue
		}
		switch {
		case !isResult:
			hung = name
		case name == hung:
			hung = wrapper
		}
	}
	return hung
}

// RecordNothingToRun books a suite package none of whose suites run (-run
// deselected them, or it declares only benchmarks), built or not: it passes as
// go test passes a package that ran no tests. No binary ran, so no time
// passed; the line keeps go test's shape for every parser that reads it.
func (c *OutputCollector) RecordNothingToRun(pkg string) {
	line := fmt.Sprintf("ok  \t%s\t0.000s %s\n", pkg, noTestsToRun)
	if c.bench {
		line = fmt.Sprintf("ok  \t%s\t0.000s\n", pkg)
	}
	c.recordFixed(pkg, line, "pass")
}

// RecordNoSuite books a package without suites as go test labels it:
// "?   <pkg>  [no test files]", or "[no suites]" for one with stdlib tests.
// One whose suites are all excluded (X_) has test files and runs none, so it
// passes as RecordNothingToRun books it.
func (c *OutputCollector) RecordNoSuite(pkg string, excluded bool) {
	if excluded {
		c.RecordNothingToRun(pkg)
		return
	}
	note := "[no test files]"
	if c.StdlibTestsByPkg[pkg] > 0 {
		// The package has stdlib tests — gotest runs suites only, so
		// "[no test files]" would be a lie. Point at the truth instead.
		note = "[no suites]"
	}
	c.recordFixed(pkg, fmt.Sprintf("?   \t%s\t%s\n", pkg, note), "skip")
}

// recordFixed books a verdict that needs no run: text output prints it in
// package order, the JSON stream gets it at once.
func (c *OutputCollector) recordFixed(pkg, line, action string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.pkgs[pkg]
	if !ok {
		s = &pkgState{}
		c.pkgs[pkg] = s
		c.order = append(c.order, pkg)
	}
	s.fixed = line
	if c.mode == RunBatchText {
		c.flushReadyText()
		return
	}
	writePackageVerdict(c.jsonWriter(), pkg, line, action)
}

// noTestsToRun is go test's note for a package that ran no tests.
const noTestsToRun = "[no tests to run]"

// noTestsWarning is what a test binary prints on stderr when it ran no
// test; go test notes the package with noTestsToRun when it sees it.
var noTestsWarning = []byte("testing: warning: no tests to run")

// warnsNoTests reports whether a line of stderr is the testing package's
// warning, whole: a test's own words that merely contain it do not count.
func warnsNoTests(stderr []byte) bool {
	for line := range bytes.SplitSeq(stderr, []byte("\n")) {
		if bytes.Equal(bytes.TrimRight(line, "\r"), noTestsWarning) {
			return true
		}
	}
	return false
}

// ranNoTests reports whether every suite binary of a package ran no test. In
// a run no pattern narrows, one whose process reported a function ran,
// whatever it printed; under a pattern the function may have run no method.
func ranNoTests(results []SuiteResult, narrowed bool) bool {
	for i := range results {
		if (!narrowed && len(results[i].Ended) > 0) || (!bytes.Contains(results[i].Stdout, noTestsWarning) && !bytes.Contains(results[i].Stderr, noTestsWarning)) {
			return false
		}
	}
	return len(results) > 0
}

// writePackageVerdict writes the summary line and verdict go test gives a
// package that ran no test binary of ours; the stream opens the package.
func writePackageVerdict(w io.Writer, pkg, summary, action string) {
	now := time.Now()
	writeJSONLine(w, map[string]any{"Time": now, "Action": "output", "Package": pkg, "Output": summary})
	writeJSONLine(w, map[string]any{"Time": now, "Action": action, "Package": pkg, "Elapsed": 0})
}

// RecordBuildFailure books a package that failed to build as a failed package
// with exit code 2 — the code reserved for build errors, distinct from exit 1
// for tests that ran and failed. Build failures travel the same collector path
// as suite results so text output, the JSON stream, and the exit code cannot
// disagree about them. In JSON modes the stream takes go test's own shape:
// the diagnostics are build-output events keyed by the build, build-fail
// ends them, and the package's verdict names the build in FailedBuild.
func (c *OutputCollector) RecordBuildFailure(pkg, msg string) {
	c.Register(pkg, 1)
	build := buildName(pkg, msg)
	c.mu.Lock()
	c.pkgs[pkg].failedBuild = build
	if c.mode != RunBatchText {
		w := c.jsonWriter()
		for line := range strings.Lines(msg) {
			writeJSONLine(w, map[string]any{"ImportPath": build, "Action": "build-output", "Output": line})
		}
		writeJSONLine(w, map[string]any{"ImportPath": build, "Action": "build-fail"})
	}
	c.mu.Unlock()
	c.RecordResult(pkg, 0, SuiteResult{Stderr: []byte(msg), ExitCode: 2})
}

// buildName is the ImportPath go test gives the build that failed: the `#`
// header of the compiler's report — `pkg` or `pkg_test [pkg.test]` — else
// the package itself.
func buildName(pkg, msg string) string {
	for line := range strings.Lines(msg) {
		if h, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(h)
		}
	}
	return pkg
}

// RecordGivenUp books a suite that never ran as failed and says why: on
// stderr, and in JSON modes as a test that failed with the reason as its
// output, so every renderer shows the suite beside its cause.
func (c *OutputCollector) RecordGivenUp(pkg string, idx int, suite, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var census *suiteCensus
	if c.mode != RunBatchText {
		census = c.verdicts.suite()
		var w bytes.Buffer
		now := time.Now()
		writeJSONLine(&w, map[string]any{"Time": now, "Action": "run", "Package": pkg, "Test": suite})
		writeJSONLine(&w, map[string]any{"Time": now, "Action": "output", "Package": pkg, "Test": suite, "Output": "    " + reason + "\n"})
		writeJSONLine(&w, map[string]any{"Time": now, "Action": "fail", "Package": pkg, "Test": suite, "Elapsed": 0})
		_, _ = c.jsonWriterTo(census).Write(stampBlock(w.Bytes()))
	}
	c.recordResultLocked(pkg, idx, SuiteResult{Target: SuiteTarget{SuiteSpec: SuiteSpec{Package: pkg, SuiteName: suite}}, Stderr: []byte(reason + "\n"), ExitCode: 1, booked: "fail"}, census)
}

// RecordStopped books a suite a stop kept from starting: skipped with the
// reason run stopping. Its package fails, as one whose suites did not run.
func (c *OutputCollector) RecordStopped(pkg string, idx int, suite string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	skip := "--- SKIP: " + suite + " (0.00s)\n"
	r := SuiteResult{Target: SuiteTarget{SuiteSpec: SuiteSpec{Package: pkg, SuiteName: suite}}, ExitCode: 1, booked: "skip"}
	var census *suiteCensus
	if c.mode == RunBatchText {
		r.Stdout = []byte(skip + "    run stopping\n")
	} else {
		var w bytes.Buffer
		now := time.Now()
		writeJSONLine(&w, map[string]any{"Time": now, "Action": "run", "Package": pkg, "Test": suite})
		writeJSONLine(&w, map[string]any{"Time": now, "Action": "output", "Package": pkg, "Test": suite, "Output": skip})
		writeJSONLine(&w, map[string]any{"Time": now, "Action": "output", "Package": pkg, "Test": suite, "Output": "    run stopping\n"})
		writeJSONLine(&w, map[string]any{"Time": now, "Action": "skip", "Package": pkg, "Test": suite, "Elapsed": 0})
		census = c.verdicts.suite()
		_, _ = c.jsonWriterTo(census).Write(stampBlock(w.Bytes()))
	}
	c.recordResultLocked(pkg, idx, r, census)
}

// NoteInterrupted says an interrupt kept a suite of pkg from starting: the
// package's verdict says so.
func (c *OutputCollector) NoteInterrupted(pkg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.pkgs[pkg]; ok {
		s.interrupted = true
	}
}

// Finalize closes a text run: it drains the packages still waiting for an
// earlier one that never reported and emits a trailing FAIL. JSON modes have
// written every verdict as it came.
func (c *OutputCollector) Finalize() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mode != RunBatchText {
		return
	}
	for c.flushed < len(c.order) {
		pkg := c.order[c.flushed]
		s := c.pkgs[pkg]
		c.flushed++
		if s.fixed != "" || s.expected > 0 && s.completed >= s.expected {
			c.flushTextPkg(s, pkg)
		}
	}
	if c.anyFailedLocked() {
		fmt.Fprintln(c.stdout, "FAIL")
	}
}

func (c *OutputCollector) CapturedJSON() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.captured.Bytes()
}

func (c *OutputCollector) AnyFailed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.anyFailedLocked()
}

func (c *OutputCollector) WorstExitCode() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.worst
}

func (c *OutputCollector) UsesTest2JSON() bool {
	return c.mode != RunBatchText || c.verify.result != nil
}

func (c *OutputCollector) EmitSkippedSuites(skippedByPkg map[string][]string) {
	// Positive selections already retain excluded suites in Result.Suites.
	// Synthetic skips would be indistinguishable from an actual guard.
	if c.mode == RunBatchText || c.verify.result != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var w bytes.Buffer
	now := time.Now()
	for _, pkg := range slices.Sorted(maps.Keys(skippedByPkg)) {
		names := skippedByPkg[pkg]
		for _, name := range names {
			testFunc := "Test" + name
			writeJSONLine(&w, map[string]any{
				"Time": now, "Action": "run", "Package": pkg, "Test": testFunc,
			})
			writeJSONLine(&w, map[string]any{
				"Time": now, "Action": "output", "Package": pkg, "Test": testFunc,
				"Output": fmt.Sprintf("--- SKIP: %s (0.00s)\n", testFunc),
			})
			writeJSONLine(&w, map[string]any{
				"Time": now, "Action": "output", "Package": pkg, "Test": testFunc,
				"Output": "    " + protocol.ExcludedLine + "\n",
			})
			writeJSONLine(&w, map[string]any{
				"Time": now, "Action": "skip", "Package": pkg, "Test": testFunc, "Elapsed": 0,
			})
		}
	}
	census := c.verdicts.suite()
	_, _ = c.jsonWriterTo(census).Write(stampBlock(w.Bytes()))
	census.end(false)
}

func (c *OutputCollector) anyFailedLocked() bool {
	for _, s := range c.pkgs {
		for i := range s.results {
			if s.results[i].ExitCode != 0 {
				return true
			}
		}
	}
	return false
}

func (c *OutputCollector) flushReadyText() {
	for c.flushed < len(c.order) {
		pkg := c.order[c.flushed]
		s := c.pkgs[pkg]
		if s.fixed == "" && (s.expected == 0 || s.completed < s.expected) {
			break
		}
		c.flushTextPkg(s, pkg)
		c.flushed++
	}
}

func (c *OutputCollector) flushTextPkg(s *pkgState, pkg string) {
	if s.fixed != "" {
		fmt.Fprint(c.stdout, s.fixed)
		return
	}
	failed := false
	dur := packageSpan(s.results)
	for i := range s.results {
		if s.results[i].ExitCode != 0 {
			failed = true
		}
	}
	if c.verbose || failed || c.list {
		for i := range s.results {
			r := &s.results[i]
			_, _ = c.stdout.Write(dropCountLines(StripTrailingStatus(r.Stdout)))
			if len(r.Stderr) > 0 {
				_, _ = c.stderr.Write(r.Stderr)
			}
		}
	}
	switch {
	case s.failedBuild != "":
		fmt.Fprintf(c.stdout, "FAIL\t%s [build failed]\n", pkg)
	case failed:
		fmt.Fprintf(c.stdout, "FAIL\nFAIL\t%s\t%.3fs\n", pkg, dur.Seconds())
	case c.verbose:
		fmt.Fprintf(c.stdout, "PASS\nok  \t%s\t%.3fs%s\n", pkg, dur.Seconds(), c.ranNothingNote(s))
	default:
		fmt.Fprintf(c.stdout, "ok  \t%s\t%.3fs%s\n", pkg, dur.Seconds(), c.ranNothingNote(s))
	}
}

// ranNothingNote is go test's note on a passing package whose binaries ran
// no test, "" otherwise.
func (c *OutputCollector) ranNothingNote(s *pkgState) string {
	if ranNoTests(s.results, c.mayRunNothing) {
		return " " + noTestsToRun
	}
	return ""
}

// jsonWriter is where JSON events no suite process wrote are written; the
// census indexes them on the way.
func (c *OutputCollector) jsonWriter() io.Writer {
	return io.MultiWriter(c.jsonTarget(), &c.verdicts)
}

// jsonWriterTo is where one suite's JSON events are written, census reading
// them apart from every other suite's. What one hold of the collector's lock
// writes ends on a whole line: the stream and the assertion index split by
// line what every suite writes.
func (c *OutputCollector) jsonWriterTo(census *suiteCensus) io.Writer {
	return io.MultiWriter(c.jsonTarget(), census)
}

// bookRunFailure books a failure that happened outside any test binary as a
// failed synthetic package, on whichever writer this mode's stream goes to.
// Text mode has no stream; the caller's stderr line is all it gets.
func (c *OutputCollector) bookRunFailure(pkg, msg string, details ...string) {
	if c.mode == RunBatchText {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.runLevel[pkg] = true
	_, _ = c.jsonTarget().Write(runFailureEvents(pkg, msg, details...))
}

// markRunLevel records pkg as one the run books for itself.
func (c *OutputCollector) markRunLevel(pkg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.runLevel[pkg] = true
}

// reportFailure writes a run's failure line to the collector's stderr.
func (c *OutputCollector) reportFailure(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fmt.Fprintf(c.stderr, format, args...)
}

func (c *OutputCollector) jsonTarget() io.Writer {
	if c.starts == nil {
		w := c.stdout
		if c.mode == RunCaptureJSON {
			w = &c.captured
		}
		if c.events != nil {
			w = io.MultiWriter(w, c.events)
		}
		w = io.MultiWriter(w, &c.assertions)
		c.starts = &startWriter{verify: &c.verify, w: w, body: w, started: map[string]bool{}, gate: c.gate, runLevel: c.runLevel, inputs: c.inputs}
		if c.manifest != nil {
			c.starts.open(c.manifest)
		}
		if c.gate == &exitGate {
			liveStream.Store(c.starts)
		}
	}
	return c.starts
}

// startWriter writes a JSON event stream, opening each package with go
// test's start event before any other event of it, exactly once. Writes may
// split a line; each is passed on whole. A write holds the gate, so an exit
// comes before or after it, never between stdout and the events file.
type startWriter struct {
	verify        *verification
	exactLeaves   map[CensusCase]bool
	groups        map[CensusCase]bool
	inputsMatched map[CensusCase]bool
	w             io.Writer
	body          io.Writer // the stream before its closing event
	digest        hash.Hash // also receives body for a run with a manifest
	buf           []byte
	started       map[string]bool
	gate          *writeGate
	// runLevel is the collector's: the packages the run booked for itself.
	runLevel map[string]bool
	// run tallies a stream its manifest opened; nil for one without.
	run *runTally
	// inputs stamps a package's verdict with its input hash; nil for none.
	inputs func(pkg string) string
}

func (s *startWriter) Write(p []byte) (int, error) {
	s.gate.mu.RLock()
	defer s.gate.mu.RUnlock()
	s.buf = append(s.buf, p...)
	for {
		i := bytes.IndexByte(s.buf, '\n')
		if i < 0 {
			break
		}
		s.writeLine(s.buf[:i+1])
		s.buf = s.buf[i+1:]
	}
	s.buf = append([]byte(nil), s.buf...)
	return len(p), nil
}

// bookExit books the run as interrupted unless the stream already holds
// that booking; the caller holds the gate, so it writes line by line.
func (s *startWriter) bookExit() {
	if s.started[interruptedPkg] {
		return
	}
	for line := range bytes.Lines(runFailureEvents(interruptedPkg, "run interrupted: ended by a further stop before its suites reported")) {
		s.writeLine(line)
	}
}

func (s *startWriter) writeLine(line []byte) {
	var ev struct {
		Gotest     *protocol.Stamp
		Key, Value string
		Time       json.RawMessage
		Action     string
		Package    string
		Test       string
		Elapsed    float64
		InputHash  string
	}
	if json.Unmarshal(line, &ev) == nil && ev.Package != "" {
		if ev.Test == "" && isVerdict(ev.Action) && !s.runLevel[ev.Package] && ev.InputHash == "" && s.inputs != nil {
			if h := s.inputs(ev.Package); h != "" {
				line, ev.InputHash = withInputHash(line, h), h
			}
		}
		key := CensusCase{Pkg: ev.Package, Path: ev.Test}
		if ev.Action == "attr" && (ev.Key == protocol.AttrExactLeaf && ev.Value == "true" ||
			ev.Key == protocol.AttrAssertions && s.verify != nil && s.verify.legacyRuntime[key.Pkg]) {
			if s.exactLeaves == nil {
				s.exactLeaves = map[CensusCase]bool{}
			}
			s.exactLeaves[key] = true
		}
		if ev.Action == "attr" && ev.Key == protocol.AttrGroup && ev.Value == "true" {
			if s.groups == nil {
				s.groups = map[CensusCase]bool{}
			}
			s.groups[key] = true
		}
		traversal := ev.Test != "" && isVerdict(ev.Action) && s.traversal(key, ev.Action)
		if isVerdict(ev.Action) {
			delete(s.groups, key)
			delete(s.exactLeaves, key)
		}
		if traversal {
			end := bytes.LastIndexByte(line, '}')
			out := append([]byte(nil), line[:end]...)
			out = append(out, `,"Traversal":true`...)
			line = append(out, line[end:]...)
		}
		s.run.count(ev.Package, ev.Test, ev.Action, ev.Elapsed, ev.InputHash, traversal, s.verify, ev.Gotest)
		switch {
		case !s.started[ev.Package] && ev.Action == "start":
			s.started[ev.Package] = true
		case !s.started[ev.Package]:
			s.started[ev.Package] = true
			start := map[string]any{"Time": ev.Time, "Action": "start", "Package": ev.Package}
			if len(ev.Time) == 0 {
				start["Time"] = time.Now()
			}
			if s.runLevel[ev.Package] {
				start["RunLevel"] = true
			}
			writeJSONLine(s.body, start)
		case ev.Action == "start":
			return
		}
	}
	_, _ = s.body.Write(line)
}

func isVerdict(action string) bool {
	return action == "pass" || action == "fail" || action == "skip"
}

// withInputHash is an event line with its package's input hash added
// before its final brace, every other byte kept.
func withInputHash(line []byte, hash string) []byte {
	end := bytes.LastIndexByte(line, '}')
	if end < 0 {
		return line
	}
	field, _ := json.Marshal(hash)
	out := make([]byte, 0, len(line)+len(field)+16)
	out = append(out, line[:end]...)
	out = append(out, `,"`+protocol.InputHashField+`":`...)
	out = append(out, field...)
	return append(out, line[end:]...)
}

func (c *OutputCollector) emitJSONPackageSummary(w io.Writer, pkg string, s *pkgState) {
	failed := false
	dur := packageSpan(s.results)
	interrupted := s.interrupted
	for i := range s.results {
		if s.results[i].ExitCode != 0 {
			failed = true
		}
		if s.results[i].CutShort && !s.results[i].DeadlineCut {
			interrupted = true
		}
	}
	now := time.Now()
	var summaryLine string
	switch {
	case s.failedBuild != "":
		summaryLine = fmt.Sprintf("FAIL\t%s [build failed]\n", pkg)
	case failed:
		summaryLine = fmt.Sprintf("FAIL\t%s\t%.3fs\n", pkg, dur.Seconds())
	default:
		summaryLine = fmt.Sprintf("ok  \t%s\t%.3fs%s\n", pkg, dur.Seconds(), c.ranNothingNote(s))
	}
	summary := map[string]any{"Time": now, "Action": "output", "Package": pkg, "Output": summaryLine}
	action := "pass"
	if failed {
		action = "fail"
	}
	verdict := map[string]any{"Time": now, "Action": action, "Package": pkg, "Elapsed": dur.Seconds()}
	if s.failedBuild != "" {
		verdict["FailedBuild"] = s.failedBuild
	}
	if interrupted {
		verdict[protocol.InterruptedField] = true
	}
	if c.runLevel[pkg] {
		summary["RunLevel"] = true
		verdict["RunLevel"] = true
	}
	writeJSONLine(w, summary)
	writeJSONLine(w, verdict)
}

// filterPackageLevelEvents writes test-level JSON events (those with a
// non-empty Test field) to w unchanged, strips package-level structural
// events (start, pass, fail, etc.) and synthesized summary lines that would
// be duplicated across per-suite test2json instances, but keeps
// package-level "output" events carrying diagnostic text (e.g. race
// detector reports, panic stack traces) that would otherwise be silently
// dropped.
func filterPackageLevelEvents(w io.Writer, data []byte) {
	for len(data) > 0 {
		idx := bytes.IndexByte(data, '\n')
		var line []byte
		if idx >= 0 {
			line = data[:idx]
			data = data[idx+1:]
		} else {
			line = data
			data = nil
		}
		if len(line) == 0 {
			continue
		}
		var ev struct {
			Test   string `json:"Test"`
			Action string `json:"Action"`
			Output string `json:"Output"`
		}
		if json.Unmarshal(line, &ev) != nil || ev.Test != "" {
			_, _ = w.Write(line)
			_, _ = w.Write([]byte{'\n'})
			continue
		}
		if ev.Action == "output" && !protocol.IsPackageSummaryLine(ev.Output) {
			_, _ = w.Write(line)
			_, _ = w.Write([]byte{'\n'})
		}
	}
}

func writeJSONLine(w io.Writer, fields map[string]any) {
	data, _ := json.Marshal(fields)
	_, _ = w.Write(data)
	_, _ = w.Write([]byte{'\n'})
}

// outputEvent is one go test -json output line for pkg.
func outputEvent(pkg, text string) []byte {
	line, _ := json.Marshal(map[string]string{"Action": "output", "Package": pkg, "Output": text})
	return append(line, '\n')
}

// packageSpan is the clock a package's suites occupied: from the first start
// to the last end. Results without a start time, as tests and replays build
// them, fall back to the sum of their durations.
func packageSpan(results []SuiteResult) time.Duration {
	var first, last time.Time
	var sum time.Duration
	timed := true
	for i := range results {
		r := &results[i]
		sum += r.Duration
		if r.Started.IsZero() {
			timed = false
			continue
		}
		end := r.Started.Add(r.Duration)
		if first.IsZero() || r.Started.Before(first) {
			first = r.Started
		}
		if end.After(last) {
			last = end
		}
	}
	if !timed || first.IsZero() {
		return sum
	}
	return last.Sub(first)
}

// noteInputs unites in what a process of pkg was seen to read; nil for a
// process not observed.
func (c *OutputCollector) noteInputs(pkg string, in *protocol.ObservedInputs) {
	if in == nil {
		in = &protocol.ObservedInputs{Blind: blindUnobserved}
	}
	if c.observed == nil {
		c.observed = map[string]*protocol.ObservedInputs{}
	}
	c.observed[pkg] = unite(c.observed[pkg], in)
}

// withInputs gives each verdict what its package's processes read: nothing
// for a package none of whose processes ran.
func (c *OutputCollector) withInputs(vs []protocol.PackageVerdict) []protocol.PackageVerdict {
	for i := range vs {
		vs[i].Inputs = c.observed[vs[i].Package]
		if vs[i].Inputs == nil {
			vs[i].Inputs = &protocol.ObservedInputs{}
		}
	}
	return vs
}

// textEvidence keeps the compact text renderer and assertion census while
// verifying positive filters against the same events as -json. A native
// testing.T.Run descendant has no entry in the framework's counts file.
func (c *OutputCollector) textEvidence(pkg string, r *SuiteResult) bool {
	tally := &runTally{}
	reader := startWriter{body: &c.assertions, run: tally, verify: &c.verify, started: map[string]bool{pkg: true}}
	var out bytes.Buffer
	var seen bool
	st := newStamper()
	for line := range bytes.Lines(r.Stdout) {
		var ev struct{ Action, Test, Output string }
		if json.Unmarshal(line, &ev) != nil {
			out.Write(line)
			continue
		}
		seen = true
		if ev.Action == "output" {
			out.WriteString(ev.Output)
		}
		if ev.Test != "" {
			reader.writeLine(st.line(line))
		}
	}
	if !seen {
		return false
	}
	r.Stdout = out.Bytes()
	if c.behaviors == nil {
		c.behaviors = &protocol.Tally{}
	}
	c.behaviors.Passed += tally.behaviors.Passed
	c.behaviors.Failed += tally.behaviors.Failed
	c.behaviors.Skipped += tally.behaviors.Skipped
	return true
}

// A fuzz wrapper counts once, but a deeper request must reach an input.
// Go reports children before parents. Consume the evidence at the target
// verdict so it cannot leak across packages or repetitions.
func (s *startWriter) traversal(key CensusCase, action string) bool {
	group := s.groups[key]
	if action == "pass" && s.verify != nil && s.verify.result != nil && len(s.verify.result.Targets) > 0 {
		_, requested := s.verify.result.Targets[key.Path]
		if requested && group {
			s.verify.observe(key.Path, "container")
		} else if requested && !s.exactLeaves[key] {
			s.verify.observe(key.Path, "unverified")
		}
		return !requested || group || !s.exactLeaves[key]
	}
	// Before group markers, a managed leaf reported its assertion count
	// (even zero), while a group that lost every child reported nothing.
	if action == "pass" && s.verify != nil && s.verify.legacyRuntime[key.Pkg] && !s.exactLeaves[key] && !inFuzz(key.Path) && s.verify.legacySkip.matches(key.Path, true) {
		return true
	}
	partial := s.verify != nil && s.verify.traversal(key.Path)
	if s.verify != nil && s.verify.result != nil && inFuzz(key.Path) {
		target, _, child := strings.Cut(key.Path, "/")
		if child {
			if !partial && !group && action == "pass" {
				if s.inputsMatched == nil {
					s.inputsMatched = make(map[CensusCase]bool)
				}
				s.inputsMatched[CensusCase{Pkg: key.Pkg, Path: target}] = true
			}
			if !partial && action == "skip" {
				s.verify.observe(key.Path, action)
			}
		} else {
			partial = partial && !s.inputsMatched[key]
			delete(s.inputsMatched, key)
		}
	}
	return action == "pass" && (group || partial)
}
