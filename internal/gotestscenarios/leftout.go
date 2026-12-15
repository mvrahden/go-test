package gotestscenarios

import (
	"strconv"

	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/internal/leftout"
)

// Unexplained reports an unbound scenario no file left out of this build
// states.
func (d *Document) Unexplained() bool {
	return d.Summary.Statuses[StatusUnbound] > d.Summary.LeftOut
}

// AddLeftOut notes on each unbound scenario the Whens that state it in
// tree, a reading of the source under other settings than the build's.
// needs holds the module-relative files the build leaves out, with what it
// lacks to hold each; a When in any other file is the build's own.
func (d *Document) AddLeftOut(specs []Spec, tree []*gotestspec.Package, moduleRoot string, needs map[string][]leftout.Need) {
	other := Bind(specs, tree, &Options{ModuleRoot: moduleRoot})
	states := map[string]*Scenario{}
	for i := range other.Scenarios {
		if sc := &other.Scenarios[i]; sc.Status != StatusUnbound {
			states[scenarioKey(sc)] = sc
		}
	}
	d.Summary.LeftOut = 0
	for i := range d.Scenarios {
		sc := &d.Scenarios[i]
		if sc.Status != StatusUnbound {
			continue
		}
		if found := states[scenarioKey(sc)]; found != nil {
			for _, w := range found.Whens {
				if lacks, ok := needs[w.File]; ok && !sc.statedAt(w.File, w.Line) {
					sc.LeftOut = append(sc.LeftOut, LeftOutPlace{Place: w, Needs: lacks})
				}
			}
		}
		if len(sc.LeftOut) > 0 {
			d.Summary.LeftOut++
		}
	}
}

func (sc *Scenario) statedAt(file string, line int) bool {
	for _, p := range sc.LeftOut {
		if p.File == file && p.Line == line {
			return true
		}
	}
	return false
}

// scenarioKey tells scenarios apart: a line of a spec file opens one.
func scenarioKey(sc *Scenario) string {
	return sc.File + ":" + strconv.Itoa(sc.Line)
}
