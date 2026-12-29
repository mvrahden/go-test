package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"time"

	"github.com/mvrahden/go-test/internal/gotestgen"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/inputhash"
	"github.com/mvrahden/go-test/internal/protocol"
)

// processStart is when this invocation began: a run's start.
var processStart = time.Now()

// runInputs are the input hashes of a run's packages, computed beside the
// run from the graph its load listed.
type runInputs struct {
	flags  []string
	done   chan struct{}
	hashes inputhash.Hashes
}

// startInputs hashes the loaded packages under the run's build flags.
func startInputs(pkgs *gotestgen.RunPackages, buildFlags []string) *runInputs {
	in := &runInputs{flags: inputhash.Flags(buildFlags), done: make(chan struct{})}
	graph := pkgs.Graph
	go func() {
		defer close(in.done)
		settings, err := inputhash.ReadSettings(context.Background(), "", buildFlags)
		if err != nil {
			return
		}
		in.hashes = inputhash.Packages(graph, settings)
	}()
	return in
}

// wait waits for the hashes until ctx ends; nil when they could not be
// made or were not made in time. Hashes already made win over an ended ctx.
func (in *runInputs) wait(ctx context.Context) inputhash.Hashes {
	if in == nil {
		return nil
	}
	select {
	case <-in.done:
		return in.hashes
	default:
	}
	select {
	case <-in.done:
		return in.hashes
	case <-ctx.Done():
		return nil
	}
}

// all waits for the hashes; nil when they could not be made.
func (in *runInputs) all() inputhash.Hashes { return in.wait(context.Background()) }

// stamp is the pipeline's view of the hashes under the context it runs
// under; nil without them.
func (in *runInputs) stamp(ctx context.Context) func(string) string {
	if in == nil {
		return nil
	}
	return func(pkg string) string { return in.wait(ctx)[pkg] }
}

// runPlan is what a run decided before it ran beside its config: its
// packages' hashes and how --changed narrowed it.
type runPlan struct {
	inputs  *runInputs
	changed *protocol.Changed
	// merge keeps in the record the packages the run left out.
	merge bool
	// only is the selection of a --changed --failed run; nil for none.
	only map[string]string
	// mode is the mode the run's verdicts are taken under.
	mode protocol.VerdictMode
	// focused marks a run some focused suite or method narrows.
	focused bool
	// declares are, under a focus, the packages declaring a test or fuzz
	// target an unfocused run runs; nil when unknown, which narrows all.
	declares map[string]bool
}

// planRun hashes the loaded packages and, under --changed, keeps only
// those of which no kept verdict, nor the checkout's record, holds a pass
// as current. It reports false when it said on stderr why the run cannot
// go on.
func planRun(cfg *ExecConfig, pkgs *gotestgen.RunPackages) (*runPlan, bool) {
	classified := gotestrunner.ClassifyGoTestArgs(cfg.GoTestArgs)
	plan := &runPlan{inputs: startInputs(pkgs, classified.BuildFlags), mode: runMode(cfg), focused: cfg.Focused}
	if plan.focused {
		plan.declares = declaringPackages(pkgs.Loaded)
	}
	if cfg.Manifest != nil {
		cfg.Manifest.Build = plan.inputs.flags
	}
	if !cfg.Changed {
		return plan, true
	}
	plan.merge = true
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: --changed: %s\n", err)
		return nil, false
	}
	rec, err := gotestrunner.ReadRunRecord(dir)
	noRecord := errors.Is(err, os.ErrNotExist) || err == nil && rec.Packages == nil
	if err != nil && !noRecord {
		fmt.Fprintf(os.Stderr, "FAIL: --changed: reading the last run's record: %s\n", err)
		return nil, false
	}
	hashes := plan.inputs.all()
	kept := map[string][]gotestrunner.KeptVerdict{}
	for _, pkg := range pkgs.Order {
		if vs := gotestrunner.KeptVerdictsOf(pkg, hashes[pkg]); len(vs) > 0 {
			kept[pkg] = vs
		}
	}
	if noRecord && len(kept) == 0 {
		fmt.Fprintf(os.Stderr, "gotest: --changed: no run of %s is recorded, so every package runs\n", dir)
		plan.changed = narrowedTo(pkgs.Order, 0)
		plan.changed.NoRecord = true
		plan.setManifest(cfg)
		return plan, true
	}
	recorded := map[string]protocol.PackageVerdict{}
	for _, p := range rec.Packages {
		recorded[p.Package] = p
	}
	failedOnly := map[string]bool{}
	keep := map[string]bool{}
	dirs := packageDirs(pkgs)
	env := gotestrunner.SuiteEnv(cfg.UpdateSnapshots, cfg.CI)
	inputsNow := func(pkg string) func(*protocol.ObservedInputs) string {
		return func(in *protocol.ObservedInputs) string { return gotestrunner.InputsChanged(in, dirs[pkg], env) }
	}
	var again rerunReasons
	for _, pkg := range pkgs.Order {
		r := recorded[pkg]
		held, failed, why, detail := judgeKept(kept[pkg], &r, hashes[pkg], plan.mode, inputsNow(pkg))
		switch {
		case failed:
			keep[pkg], failedOnly[pkg] = true, true
		case !held:
			keep[pkg] = true
			again.note(why, detail)
		}
	}
	again.say(os.Stderr)
	if cfg.ChangedFailed {
		only := gotestrunner.RerunSelection(rec.Failed)
		cfg.Only = map[string]string{}
		for pkg := range keep {
			sel, failed := only[pkg]
			if failedOnly[pkg] && failed {
				cfg.Only[pkg] = sel
			} else {
				cfg.Only[pkg] = ""
			}
		}
		plan.only = cfg.Only
	}
	unchanged := len(pkgs.Order) - len(keep)
	narrowPackages(pkgs, keep)
	plan.changed = narrowedTo(pkgs.Order, unchanged)
	plan.setManifest(cfg)
	return plan, true
}

// packageDirs are the directories of the packages pkgs lists.
func packageDirs(pkgs *gotestgen.RunPackages) map[string]string {
	out := map[string]string{}
	for _, p := range pkgs.Graph {
		if p.Dir != "" {
			out[inputhash.PackageOf(p)] = p.Dir
		}
	}
	for _, lr := range pkgs.Loaded {
		out[lr.PkgPath] = lr.PkgDir
	}
	return out
}

// narrowedTo is the narrowing of a run that runs pkgs and left out
// unchanged packages.
func narrowedTo(pkgs []string, unchanged int) *protocol.Changed {
	sorted := slices.Sorted(slices.Values(pkgs))
	if sorted == nil {
		sorted = []string{}
	}
	return &protocol.Changed{Ran: len(sorted), Unchanged: unchanged, Packages: sorted}
}

// planReport is planRun for spec and summary, whose run always opens a
// stream with its manifest.
func planReport(cfg *ExecConfig, pkgs *gotestgen.RunPackages) (*runPlan, bool) {
	cfg.Manifest = runManifest()
	return planRun(cfg, pkgs)
}

func (p *runPlan) setManifest(cfg *ExecConfig) {
	if cfg.Manifest != nil {
		cfg.Manifest.Changed = p.changed
	}
}

// narrowPackages keeps of pkgs those keep names.
func narrowPackages(pkgs *gotestgen.RunPackages, keep map[string]bool) {
	pkgs.Loaded = slices.DeleteFunc(pkgs.Loaded, func(lr *gotestgen.LoadResult) bool { return !keep[lr.PkgPath] })
	pkgs.Broken = slices.DeleteFunc(pkgs.Broken, func(b gotestgen.BrokenPackage) bool { return !keep[b.PkgPath] })
	pkgs.NoTestFiles = slices.DeleteFunc(pkgs.NoTestFiles, func(p string) bool { return !keep[p] })
	pkgs.Order = slices.DeleteFunc(pkgs.Order, func(p string) bool { return !keep[p] })
}

// recordOptions are what a run's record holds beside what the pipeline
// judged.
type recordOptions struct {
	plan       *runPlan
	eventsFile string
	baseline   string
	// stream is the stream kept beside the record; nil for none.
	stream *gotestrunner.RunStream
	// narrowed reports whether a package ran a part of its tests.
	narrowed func(pkg string) bool
}

// narrowedBy is the narrowing a run makes of each package: flags that
// select tests or leave none to run, --group and --skip-group narrow all,
// a focused suite or method every package declaring a test it can leave
// out; --failed every package it does not rerun whole.
func narrowedBy(cfg *ExecConfig, plan *runPlan) func(string) bool {
	all := gotestrunner.SelectsTests(cfg.GoTestArgs) || len(cfg.Groups)+len(cfg.SkipGroups) > 0
	focused := func(pkg string) bool {
		return plan != nil && plan.focused && (plan.declares == nil || plan.declares[pkg])
	}
	only := cfg.Only
	if plan != nil && plan.only != nil {
		only = plan.only
	}
	return func(pkg string) bool {
		if all || focused(pkg) {
			return true
		}
		if only == nil {
			return false
		}
		sel, ok := only[pkg]
		return !ok || sel != ""
	}
}

// saveRun leaves the run's record for --failed and --changed, and in the
// checkout's history with its kept stream; it says on stderr when it
// cannot. A stream the record does not keep is removed.
func saveRun(result *gotestrunner.PipelineResult, code int, manifest *protocol.Manifest, opts recordOptions) []protocol.FailedUnit {
	defer opts.stream.Discard()
	if result == nil || result.Judged == nil || manifest == nil {
		return nil
	}
	if os.Getenv(protocol.EnvMutantOverlay) != "" {
		return result.Failed // a run on audit --mutate's mutants is not of the tree
	}
	dir, err := os.Getwd()
	if err != nil {
		return result.Failed
	}
	res := *result.Judged
	res.ExitCode = code
	rec := protocol.RunRecord{Dir: dir, Manifest: *manifest, Result: res, Failed: result.Failed, Packages: slices.Clone(result.Packages), EventsFile: absPath(opts.eventsFile), Started: processStart.UTC()}
	rec.StreamDigest = result.StreamDigest
	var mode protocol.VerdictMode
	if opts.plan != nil {
		mode = opts.plan.mode
	}
	stampRecord(&rec, mode, opts.narrowed, result.Unattributed)
	merge := opts.plan != nil && opts.plan.merge
	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals...)
	defer stop()
	opts.stream.End(code)
	now := time.Now()
	var review []byte
	if len(result.ReviewCases) > 0 || opts.baseline != "" {
		review, err = gotestrunner.EncodeReview(&rec, result.ReviewCases)
		if opts.baseline != "" {
			if err == nil {
				err = gotestrunner.ExportReview(opts.baseline, &rec, review)
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "gotest: baseline unavailable: %s\n", err)
			}
		}
	}
	if err := gotestrunner.SaveRun(ctx, os.Stderr, rec, merge, now, opts.stream, review); err != nil {
		fmt.Fprintf(os.Stderr, "gotest: the run is not recorded for --failed: %s\n", err)
	}
	if err := gotestrunner.KeepVerdicts(ctx, os.Stderr, rec.Packages, processStart, now); err != nil {
		fmt.Fprintf(os.Stderr, "gotest: the run's verdicts are not kept for --changed: %s\n", err)
	}
	return result.Failed
}

// keptStream is the stream a recorded run keeps beside its record: none
// for a run given --events-file, or one on audit --mutate's mutants.
func keptStream(own OwnFlags) *gotestrunner.RunStream { //nolint:gocritic // hugeParam: OwnFlags is passed by value everywhere
	if own.Given("--events-file") || os.Getenv(protocol.EnvMutantOverlay) != "" {
		return nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	return gotestrunner.NewRunStream(dir)
}

// runSink is where a run tees its stream: the --events-file, else the
// stream kept beside its record.
func runSink(own OwnFlags, events *os.File) (io.Writer, *gotestrunner.RunStream) { //nolint:gocritic // hugeParam: OwnFlags is passed by value everywhere
	if events != nil {
		return events, nil
	}
	s := keptStream(own)
	return keptWriter(s), s
}

// keptWriter is s as a run's events writer: nil, not a nil *RunStream in
// an interface, for none.
func keptWriter(s *gotestrunner.RunStream) io.Writer {
	if s == nil {
		return nil
	}
	return s
}

func absPath(path string) string {
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
