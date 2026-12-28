package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/internal/inputhash"
	"github.com/mvrahden/go-test/internal/protocol"
)

// streamBuild is the build flags the run of events stamped its hashes
// under, as its manifest names them.
func streamBuild(events []gotestspec.TestEvent) []string {
	if run, ok := gotestspec.RunOf(events); ok {
		return run.Manifest.Build
	}
	return nil
}

// currentHashes are the input hashes the working tree's packages have now,
// under the build flags a stream's run recorded: the packages pkgs names.
func currentHashes(ctx context.Context, pkgs, build []string) (inputhash.Hashes, error) {
	if len(pkgs) == 0 {
		return inputhash.Hashes{}, nil
	}
	return inputhash.Current(ctx, "", pkgs, build, gotestrunner.StripNonLoadFlags(build))
}

func sourceFreshness(ctx context.Context, tree []*gotestspec.Package, build []string) (inputhash.Hashes, map[string]string, error) {
	var hashed []string
	for _, pkg := range tree {
		if pkg.InputHash != "" && !pkg.RunLevel {
			hashed = append(hashed, pkg.Path)
		}
	}
	current, dirs, err := inputhash.CurrentWithDirs(ctx, "", hashed, build, gotestrunner.StripNonLoadFlags(build))
	if err != nil {
		return nil, nil, fmt.Errorf("--check-fresh: %w", err)
	}
	gotestspec.MarkFreshness(tree, current)
	return current, dirs, nil
}

func markFreshness(ctx context.Context, tree []*gotestspec.Package, events []gotestspec.TestEvent) error {
	_, _, err := sourceFreshness(ctx, tree, streamBuild(events))
	return err
}

func markReplayFreshness(ctx context.Context, tree []*gotestspec.Package, events []gotestspec.TestEvent, digest string) error {
	build := streamBuild(events)
	current, dirs, err := sourceFreshness(ctx, tree, build)
	if err != nil {
		return err
	}
	dir, _ := os.Getwd()
	record := localRecordOf(dir, digest, events)
	review := newReuseCheck(dir)
	packages := make(map[string]*protocol.PackageVerdict)
	if record != nil {
		for i := range record.Packages {
			p := &record.Packages[i]
			packages[p.Package] = p
		}
	}
	for _, pkg := range tree {
		if !pkg.RunLevel && pkg.Status != gotestspec.StatusNone {
			pkg.Reuse = review.packageReuse(pkg.Path, packages[pkg.Path], current[pkg.Path], dirs[pkg.Path], build)
		}
	}
	return nil
}

func replayEvents(r io.Reader, checkFresh bool) ([]gotestspec.TestEvent, string, error) {
	if checkFresh {
		return gotestspec.ParseReplay(r)
	}
	events, err := gotestspec.ParseEvents(r)
	return events, "", err
}

func localRecordOf(dir, digest string, events []gotestspec.TestEvent) *protocol.RunRecord {
	if digest == "" || len(events) == 0 {
		return nil
	}
	end := &events[len(events)-1]
	if end.Package != protocol.RunPackage || !end.RunLevel || end.Result == nil {
		return nil
	}
	for i := range events[:len(events)-1] {
		ev := &events[i]
		if ev.Package == protocol.RunPackage && ev.RunLevel && ev.Result != nil {
			return nil
		}
	}
	// Kept results come from this checkout, and imported results are never
	// allowed to supply observations. Match the body and the close's facts
	// before using any local record.
	kept, _ := gotestrunner.KeptRuns(dir)
	for i := range kept {
		rec := &kept[i].Record
		if !rec.Imported && digest == rec.StreamDigest && reflect.DeepEqual(&rec.Result, end.Result) {
			return rec
		}
	}
	return nil
}

type reuseCheck struct {
	prefix string
	mode   protocol.VerdictMode
	env    []string
}

func newReuseCheck(dir string) reuseCheck {
	prefix := "gotest"
	if mod := findModule(dir); mod != nil {
		prefix = mod.command(dir)
	}
	mode := runMode(&ExecConfig{CI: detectCIEnv()})
	return reuseCheck{prefix: prefix, mode: mode, env: gotestrunner.SuiteEnv(false, mode.Policy)}
}

func (c reuseCheck) packageReuse(pkg string, recorded *protocol.PackageVerdict, hash, dir string, build []string) *gotestspec.LocalReuse {
	status := "rerun"
	var reason string
	switch {
	case recorded == nil:
		status, reason = "unavailable", "no matching local run record"
	case recorded.Verdict != "pass":
		reason = "the recorded verdict is " + recorded.Verdict
	case recorded.InputHash == "":
		status, reason = "unavailable", "the record has no source hash"
	case hash == "":
		status, reason = "unavailable", "the package could not be checked in the working tree"
	case recorded.InputHash != hash:
		reason = "the package source or build inputs changed"
	case recorded.Narrowed:
		reason = "the recorded verdict does not cover the whole package"
	default:
		held, why, detail := judgeVerdict(recorded, hash, c.mode, func(in *protocol.ObservedInputs) string {
			if dir == "" && len(in.Files) > 0 {
				return "the package working directory"
			}
			return gotestrunner.InputsChanged(in, dir, c.env)
		})
		if held {
			return &gotestspec.LocalReuse{Status: "reusable"}
		}
		switch why {
		case againMode:
			reason = "the recorded mode does not cover this run's -short and --ci"
		case againBlind:
			status, reason = "unavailable", "observed inputs cannot all be checked: "+detail
		case againReadDiffs:
			reason = "observed inputs changed or cannot be checked: " + detail
		}
	}
	words := []string{c.prefix}
	for _, flag := range build {
		words = append(words, shellQuote(flag))
	}
	words = append(words, shellQuote(pkg))
	return &gotestspec.LocalReuse{Status: status, Reason: reason, Rerun: strings.Join(words, " ")}
}

// refuseWithoutInput reports, on stderr, a flag about a saved stream given
// without --input. Suppressing the verdict of a real run would turn a red
// pipeline green: --render-only makes sense only where the exit code
// describes a rendering. A run's own verdicts are current by construction,
// so --check-fresh has nothing to judge. --changed beside --input selects
// nothing to run.
func refuseWithoutInput(own OwnFlags, input string) bool {
	switch {
	case input != "" && own.Bool("--changed"):
		fmt.Fprintln(os.Stderr, "FAIL: --changed selects the packages a run runs, and --input runs nothing")
	case input != "":
		return false
	case own.Bool("--render-only"):
		fmt.Fprintln(os.Stderr, "FAIL: --render-only requires --input")
	case own.Bool("--check-fresh"):
		fmt.Fprintln(os.Stderr, "FAIL: --check-fresh judges a saved stream against the working tree and requires --input")
	default:
		return false
	}
	return true
}
