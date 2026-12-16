package main

import (
	"fmt"
	"io"

	"github.com/mvrahden/go-test/internal/gotestgen"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
)

// runMode is the mode the run's verdicts are taken under.
func runMode(cfg *ExecConfig) protocol.VerdictMode {
	return protocol.VerdictMode{Policy: cfg.CI, Short: gotestrunner.ShortMode(cfg.GoTestArgs)}
}

// stampRecord gives each package of rec the run's mode, fails those a
// failure of the run names and marks those narrowed reports. A failure no
// package explains, unattributed or an exit code without a failed package,
// marks every pass: none of them is a verdict of the whole run.
func stampRecord(rec *protocol.RunRecord, mode protocol.VerdictMode, narrowed func(string) bool, unattributed bool) {
	failed := map[string]bool{}
	for _, u := range rec.Failed {
		failed[u.Package] = true
	}
	explained := len(rec.Failed) > 0
	for i := range rec.Packages {
		p := &rec.Packages[i]
		if failed[p.Package] {
			p.Verdict = "fail"
		}
		explained = explained || p.Verdict == "fail"
		m := mode
		p.Mode = &m
		if narrowed != nil && narrowed(p.Package) {
			p.Narrowed = true
		}
	}
	if unattributed || rec.Result.ExitCode != 0 && !explained {
		for i := range rec.Packages {
			if rec.Packages[i].Verdict == "pass" {
				rec.Packages[i].Narrowed = true
			}
		}
	}
}

// declaringPackages are the packages of loaded declaring a test method or
// fuzz target an unfocused run runs, excluded ones aside; nil when the
// suites cannot be read.
func declaringPackages(loaded []*gotestgen.LoadResult) map[string]bool {
	out := map[string]bool{}
	for _, lr := range loaded {
		suites, err := gotestgen.CollectFromLoaded([]*gotestgen.LoadResult{lr})
		if err != nil {
			return nil
		}
		effective, _, _ := suites.ReduceInRun(false)
		for _, s := range effective {
			if len(s.TestCases())+len(s.Fuzzers()) > 0 {
				out[lr.PkgPath] = true
			}
		}
	}
	return out
}

// Why --changed runs again a package unchanged since its verdict.
const (
	againNot       = iota // held current, or changed: nothing to say
	againMode             // a mode that does not cover the run's
	againBlind            // inputs that cannot all be seen
	againReadDiffs        // an input that differs now
)

// judgeVerdict reports whether --changed holds r as current for a package
// whose hash is hash under a run of mode, inputsNow naming the first of its
// inputs that differs now; else why, when only its mode or its inputs keep
// it from being so, and the input or the reason. An entry the record lacks
// is the zero value: never held.
func judgeVerdict(r *protocol.PackageVerdict, hash string, mode protocol.VerdictMode, inputsNow func(*protocol.ObservedInputs) string) (held bool, why int, detail string) {
	switch {
	case r.InputHash == "" || r.InputHash != hash || r.Narrowed:
		return false, againNot, ""
	case !r.Mode.Covers(mode):
		return false, againMode, ""
	case r.Inputs == nil:
		return false, againBlind, "the record keeps none"
	case r.Inputs.Blind != "":
		return false, againBlind, r.Inputs.Blind
	}
	if changed := inputsNow(r.Inputs); changed != "" {
		return false, againReadDiffs, changed
	}
	return true, againNot, ""
}

// judgeKept is judgeVerdict over the verdicts kept for a package's hash,
// newest run first, and r, its verdict in the record: failed when a
// failure of that hash comes before any pass that stands, or r is one;
// else held when a pass stands. r decides alone when nothing is kept.
func judgeKept(kept []gotestrunner.KeptVerdict, r *protocol.PackageVerdict, hash string, mode protocol.VerdictMode, inputsNow func(*protocol.ObservedInputs) string) (held, failed bool, why int, detail string) {
	held, why, detail = judgeVerdict(r, hash, mode, inputsNow)
	if held && r.Verdict == "fail" {
		return false, true, againNot, ""
	}
	if len(kept) == 0 {
		return held, false, why, detail
	}
	why, detail = againNot, ""
	for i := range kept {
		k := &kept[i]
		if k.Verdict == "fail" {
			return false, true, againNot, ""
		}
		v := protocol.PackageVerdict{Verdict: k.Verdict, InputHash: hash, Mode: k.Mode, Inputs: k.Inputs}
		ok, w, d := judgeVerdict(&v, hash, mode, inputsNow)
		if ok {
			return true, false, againNot, ""
		}
		if why == againNot {
			why, detail = w, d
		}
	}
	return false, false, why, detail
}

// rerunReasons counts the unchanged packages --changed runs again, by why,
// with the first input or reason of each.
type rerunReasons struct {
	n     [4]int
	first [4]string
}

func (a *rerunReasons) note(why int, detail string) {
	if why == againNot {
		return
	}
	if a.n[why] == 0 {
		a.first[why] = detail
	}
	a.n[why]++
}

// say tells stderr of each reason that ran a package again.
func (a *rerunReasons) say(w io.Writer) {
	if n := a.n[againMode]; n > 0 {
		fmt.Fprintf(w, "gotest: --changed: %d unchanged package(s) run again: the record does not hold their verdict under this run's -short and --ci\n", n)
	}
	if n := a.n[againBlind]; n > 0 {
		fmt.Fprintf(w, "gotest: --changed: %d unchanged package(s) run again: what their tests read cannot all be seen, first because %s\n", n, a.first[againBlind])
	}
	if n := a.n[againReadDiffs]; n > 0 {
		fmt.Fprintf(w, "gotest: --changed: %d unchanged package(s) run again: what their tests read changed, first %s\n", n, a.first[againReadDiffs])
	}
}
