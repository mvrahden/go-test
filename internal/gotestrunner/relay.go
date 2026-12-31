package gotestrunner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// test2jsonPath names the converter binary, resolved once per run: the go
// front-end costs 60-145ms per launch, the tool itself under 5ms. It is
// empty when the path cannot be resolved.
var test2jsonPath = sync.OnceValue(func() string {
	return resolveTest2JSON(func() ([]byte, error) {
		return exec.Command("go", "tool", "-n", "test2json").Output()
	})
})

// PrepareTest2JSON overlaps the toolchain lookup with package discovery.
// converterCmd shares the same once value and waits if discovery wins.
func PrepareTest2JSON() { test2jsonPath() }

func resolveTest2JSON(locate func() ([]byte, error)) string {
	out, err := locate()
	if err != nil {
		return ""
	}
	path := strings.TrimSpace(string(out))
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return ""
	}
	return path
}

// converterArgv is the converter as a filter, reading the suite's output on
// stdin; without a resolved path it goes through the go tool launcher.
func converterArgv(converter, pkg string) []string {
	argv := []string{converter}
	if converter == "" {
		argv = []string{"go", "tool", "test2json"}
	}
	return append(argv, "-p", pkg, "-t")
}

// converterCmd is a converter for pkg, started apart from any suite's tree
// (see converterAttr).
func converterCmd(ctx context.Context, pkg, dir string) *exec.Cmd {
	argv := converterArgv(test2jsonPath(), pkg)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // G204: the Go toolchain's own converter
	cmd.Dir = dir
	cmd.SysProcAttr = converterAttr()
	// The launcher's own converter child can hold the output open past it.
	cmd.WaitDelay = converterGrace
	return cmd
}

// converterGrace bounds the wait for a converter once its input has ended.
const converterGrace = 5 * time.Second

// converterFeedBound bounds how long a converter may take to read what the
// suite wrote, counted from the end of the suite's output; a variable so
// tests can shorten it.
var converterFeedBound = time.Minute

// reconvertBound bounds a conversion of a whole stream after the suite ended.
const reconvertBound = time.Minute

// converterStarted sees each converter a relay starts; a variable so tests
// can reach one.
var converterStarted = func(*os.Process) {}

// relay turns a suite's output into test2json events beside the suite: the
// suite writes stdout and stderr to the relay as one stream, which it keeps
// and hands on to a converter of its own, so nothing aimed at the suite ever
// reaches the converter. The converter is fed apart from the keeping, so one
// slow to read never holds up the reading of the suite's output. A converter
// that ends early is replaced once the suite has ended, by a fresh one over
// the whole stream.
type relay struct {
	pkg, suite, dir string
	events, stderr  *bytes.Buffer
	// live relays the events as the converter writes them; nil for none.
	live *liveSuite

	// raw is written only by the suite's output copier, under mu, and read
	// by the feeder and once the suite's output is drained.
	raw bytes.Buffer

	mu    sync.Mutex
	more  *sync.Cond    // raw grew, or the input ended
	fed   int           // how much of raw the feeder has taken
	ended bool          // the input is whole: raw, then tail
	tail  []byte        // what follows raw
	fedUp chan struct{} // closed once the feeder is done

	cmd      *exec.Cmd // nil when the converter did not start
	stdin    io.WriteCloser
	exited   chan struct{} // closed once the converter has been waited for
	waitErr  error
	startErr error
	writeErr error // the feeder's; read once it is done
	early    bool  // the converter exited before its input ended
	stalled  bool  // it had not taken its input converterFeedBound after it ended
	timedOut bool  // it had not exited converterGrace after taking its input
}

// startRelay starts a converter for target that writes its events to events,
// and to live as well when it is not nil, and its own complaints to stderr.
// A converter that does not start leaves the relay keeping the stream alone,
// which finish converts.
func startRelay(target SuiteTarget, events, stderr *bytes.Buffer, live *liveSuite) *relay { //nolint:gocritic // hugeParam: as startSuite
	r := &relay{pkg: target.Package, suite: target.SuiteName, dir: target.Dir, events: events, stderr: stderr, live: live}
	r.more = sync.NewCond(&r.mu)
	cmd := converterCmd(context.Background(), r.pkg, r.dir)
	cmd.Stdout, cmd.Stderr = io.Writer(events), stderr
	if live != nil {
		cmd.Stdout = io.MultiWriter(events, live)
	}
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		r.startErr = err
		return r
	}
	converterStarted(cmd.Process)
	r.cmd, r.stdin, r.exited, r.fedUp = cmd, stdin, make(chan struct{}), make(chan struct{})
	go func() {
		r.waitErr = cmd.Wait()
		close(r.exited)
	}()
	go r.feed()
	return r
}

// Write keeps p for the feeder and never waits for the converter. The
// suite's output is never refused.
func (r *relay) Write(p []byte) (int, error) {
	r.mu.Lock()
	r.raw.Write(p)
	r.mu.Unlock()
	r.more.Signal()
	return len(p), nil
}

// feed hands the converter what Write kept, as it comes, then the tail and
// the end of its input. A write the converter refuses ends it.
func (r *relay) feed() {
	defer close(r.fedUp)
	defer func() { _ = r.stdin.Close() }()
	for {
		r.mu.Lock()
		for r.fed == r.raw.Len() && !r.ended {
			r.more.Wait()
		}
		// Bytes once kept never change, so they are written unlocked.
		chunk, last := r.raw.Bytes()[r.fed:], r.ended
		r.fed = r.raw.Len()
		if last {
			chunk = append(chunk[:len(chunk):len(chunk)], r.tail...)
		}
		r.mu.Unlock()
		if len(chunk) > 0 {
			if _, err := r.stdin.Write(chunk); err != nil {
				r.writeErr = err
				return
			}
		}
		if last {
			return
		}
	}
}

// finish ends the relay once the suite has exited with status and its output
// is drained: the converter gets the crash tail and the end of its input, and
// one that ended early, or never started, is replaced by a fresh converter
// over the whole stream, whose events replace the first's. It fails when the
// stream could not be converted at all.
func (r *relay) finish(status int) error {
	tail := crashTail(r.raw.Bytes(), status)
	r.end(tail)
	how := r.endedEarly()
	if how == "" {
		r.raw = bytes.Buffer{}
		return nil
	}
	in := io.MultiReader(bytes.NewReader(r.raw.Bytes()), bytes.NewReader(tail))
	events, stderr, err := convert(r.pkg, r.dir, in)
	if err != nil {
		fmt.Fprintf(r.stderr, "gotest: %s %s: the converter ended early (%s), and converting the suite's output again failed: %v; its output follows\n", r.pkg, r.suite, how, err)
		r.stderr.Write(r.raw.Bytes())
		return err
	}
	r.events.Reset()
	r.events.Write(events)
	if r.live != nil {
		r.live.redo(events)
	}
	r.stderr.Write(stderr)
	fmt.Fprintf(r.stderr, "gotest: %s %s: the converter ended early (%s); the suite's output was converted again\n", r.pkg, r.suite, how)
	r.raw = bytes.Buffer{}
	return nil
}

// discard ends the converter of a suite that never started.
func (r *relay) discard() { r.end(nil) }

// end ends the converter's input after tail, then waits for the converter:
// converterFeedBound at most to take what is left, and converterGrace at
// most to exit after, before it is killed.
func (r *relay) end(tail []byte) {
	if r.cmd == nil {
		return
	}
	select {
	case <-r.exited:
		r.early = true
	default:
	}
	r.mu.Lock()
	r.ended, r.tail = true, tail
	r.mu.Unlock()
	r.more.Signal()
	bound := time.NewTimer(converterFeedBound)
	defer bound.Stop()
	select {
	case <-r.exited:
	case <-bound.C:
		r.stalled = true
	case <-r.fedUp:
		grace := time.NewTimer(converterGrace)
		defer grace.Stop()
		select {
		case <-r.exited:
		case <-grace.C:
			r.timedOut = true
		}
	}
	if r.stalled || r.timedOut {
		_ = r.cmd.Process.Kill()
	}
	<-r.exited
	// A feeder still writing, to a pipe something else holds open, ends here.
	_ = r.stdin.Close()
	<-r.fedUp
}

// endedEarly says how the converter ended before it had converted the whole
// stream, empty when it did.
func (r *relay) endedEarly() string {
	switch {
	case r.startErr != nil:
		return "it did not start: " + r.startErr.Error()
	case r.stalled:
		return fmt.Sprintf("it had not taken the suite's output %s after it ended, and was killed", converterFeedBound)
	case r.timedOut:
		return fmt.Sprintf("it had not exited %s after its input ended, and was killed", converterGrace)
	case r.waitErr != nil:
		return r.waitErr.Error()
	case r.early:
		return "it exited before the suite's output ended"
	case r.writeErr != nil:
		return "a write to it failed: " + r.writeErr.Error()
	}
	return ""
}

// convert runs a fresh converter over in.
func convert(pkg, dir string, in io.Reader) (events, stderr []byte, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), reconvertBound)
	defer cancel()
	cmd := converterCmd(ctx, pkg, dir)
	var out, errOut bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, &out, &errOut
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			err = errors.Join(err, ctx.Err())
		}
		return nil, nil, err
	}
	return out.Bytes(), errOut.Bytes(), nil
}

// markFraming opens each line a test binary frames for the converter under
// -test.v=test2json.
const markFraming = '\x16'

// crashTail ends a stream the suite left without its final result line, as
// a crash or an exit mid-run leaves it: FAIL for a status other than 0, PASS
// for 0, a TestMain that returned without m.Run. A converter reading a stream
// sets its result, and releases the verdicts it holds back, only on that
// line. Empty for a stream that ends with one.
func crashTail(raw []byte, status int) []byte {
	if endsWithResult(raw) {
		return nil
	}
	tail := string(markFraming) + "FAIL\n"
	if status == 0 {
		tail = string(markFraming) + "PASS\n"
	}
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		// A cut last line: the tail starts a line of its own.
		tail = "\n" + tail
	}
	return []byte(tail)
}

// endsWithResult reports whether the last framed line of raw is the binary's
// final PASS or FAIL. Only whole lines count: the converter reads a cut one
// as output.
func endsWithResult(raw []byte) bool {
	end := bytes.LastIndexByte(raw, '\n')
	for end >= 0 {
		start := bytes.LastIndexByte(raw[:end], '\n') + 1
		line := raw[start:end]
		end = start - 1
		if len(line) == 0 || line[0] != markFraming {
			continue
		}
		result := strings.TrimSuffix(string(line[1:]), "\r")
		return result == "PASS" || result == "FAIL" || strings.HasPrefix(result, "FAIL\t")
	}
	return false
}
