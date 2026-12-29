package gotestaudit

import (
	"strconv"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/internal/protocol"
)

// BaselineDecision keeps implicit runtime evidence separate from the
// streams that participate in the user's evidence policy.
type BaselineDecision struct {
	Origin string `json:"origin"`
	Commit string `json:"commit"`
	Reason string `json:"reason,omitempty"`
}

// ReviewHead is a verified head, either an explicit stream or a local
// projection. The base can never supply flags to run on this machine.
type ReviewHead struct {
	Identity gotestrunner.ReviewIdentity
	Local    *gotestrunner.ReviewBaseline
	Stream   *StreamInput
	Build    []string
}

func StreamHead(in *StreamInput) (*ReviewHead, string) {
	if len(in.Events) == 0 {
		return nil, "empty head stream"
	}
	m, result, why := runtimeManifest(in.Events)
	if why != "" {
		return nil, why
	}
	id, why := gotestrunner.ReviewRun(m, result, false)
	if why != "" {
		return nil, why
	}
	for _, p := range id.Packages {
		if !in.Fresh[p] {
			return nil, "the head stream lacks current source hashes"
		}
	}
	return &ReviewHead{Identity: id, Stream: in, Build: m.Build}, ""
}

// AddBaseline only updates the advisory comparison. In particular no
// implicit evidence changes findings, policy classes, or exit status.
func AddBaseline(d *Document, base, head *Record, b *gotestrunner.ReviewBaseline, h *ReviewHead) {
	r := new(RuntimeComparison)
	var live runtimeSide
	if h.Local != nil {
		live = projectedRun(head, h.Local, h.Build)
	} else {
		tree := readStream(h.Stream, indexRecord(head), &d.Head)
		var why string
		live, why = runtimeRun(&tree, &d.Head)
		if why != "" {
			d.Baseline.Reason = why
			return
		}
		at := 0
		r.HeadStream = &at
	}
	previous := projectedRun(base, b, h.Build)
	d.RuntimeComparison = compareSides(d, base, head, previous, live, r)
	linkHelperLosses(d)
}

// Let the normal tree builder resolve slashes, twin packages and repeated
// names. These transient events never enter the evidence stream list.
func projectedRun(record *Record, b *gotestrunner.ReviewBaseline, build []string) runtimeSide {
	events := make([]gotestspec.TestEvent, 0, 3*len(b.Cases)+len(b.Identity.Packages))
	for i := range b.Cases {
		c := &b.Cases[i]
		e := gotestspec.TestEvent{Package: c.Package, Test: c.Test, Gotest: c.Stamp, Action: gotestspec.ActionRun}
		events = append(events, e)
		if c.Assertions != nil {
			attr := e
			attr.Action, attr.Key, attr.Value = gotestspec.ActionAttr, protocol.AttrAssertions, strconv.Itoa(*c.Assertions)
			events = append(events, attr)
		}
		e.Action = gotestspec.ActionPass
		if c.Skipped {
			e.Action = gotestspec.ActionSkip
		}
		events = append(events, e)
	}
	for _, p := range b.Identity.Packages {
		events = append(events, gotestspec.TestEvent{Package: p, Action: gotestspec.ActionPass})
	}
	st := &streamTree{pkgs: map[string]*gotestspec.Package{}}
	st.byCommit.current = true
	st.stream.Run = &StreamRun{}
	if b.Identity.Short {
		st.stream.Run.Args = []string{"-short"}
	}
	for _, p := range gotestspec.BuildTree(events, gotestspec.WithDeclarations(indexRecord(record).twins)) {
		st.pkgs[p.Path] = p
	}
	side := runtimeSide{tree: st, build: build, passed: b.Passed, scopes: map[string]protocol.SuiteScope{}}
	for _, s := range b.Suites {
		side.scopes[pathKey(s.Package, []string{s.Test})] = s
	}
	return side
}
