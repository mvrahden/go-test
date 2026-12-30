package main

import (
	"context"
	"os"
	"slices"
	"time"

	"github.com/mvrahden/go-test/internal/gotestaudit"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
)

// discover never runs tests or falls back from an explicit file to an
// unrelated run. Absence of either side leaves the source review intact.
func (a *auditArgs) discover(doc *gotestaudit.Document, base, head *gotestaudit.Record, g *gitBase, inputs []gotestaudit.StreamInput) {
	decision := &gotestaudit.BaselineDecision{Origin: "local", Commit: g.commit}
	doc.Baseline = decision
	if a.baseline != "auto" {
		decision.Origin = "file"
	}
	if len(inputs) > 1 {
		decision.Reason = "multiple head streams were supplied"
		return
	}
	cwd, err := os.Getwd()
	if err != nil {
		decision.Reason = "working directory unavailable"
		return
	}
	revision, err := git(cwd, "rev-parse", "HEAD")
	if err != nil {
		decision.Reason = "head revision unavailable"
		return
	}
	var history []gotestrunner.KeptRun
	dir, _ := gotestrunner.HistoryDir(cwd)
	if len(inputs) == 0 || a.baseline == "auto" {
		history, _ = gotestrunner.KeptRuns(cwd)
	}
	var h *gotestaudit.ReviewHead
	var latest *gotestrunner.KeptRun
	if len(inputs) == 1 {
		h, decision.Reason = gotestaudit.StreamHead(&inputs[0])
	} else {
		latest = localHead(history, head, revision)
		if latest == nil {
			decision.Reason = "no local head run for this revision and selection"
			return
		}
		r := &latest.Record
		h = &gotestaudit.ReviewHead{Build: r.Manifest.Build}
		h.Identity, decision.Reason = gotestrunner.ReviewRun(&r.Manifest, &r.Result, false)
		if decision.Reason != "" {
			decision.Reason = "latest head: " + decision.Reason
		}
	}
	if decision.Reason != "" {
		return
	}
	if h.Identity.Commit != revision {
		decision.Reason = "the head run is from another commit"
		return
	}
	var previous *gotestrunner.ReviewBaseline
	if a.baseline == "auto" {
		previous, decision.Reason = localBase(dir, history, g.commit, &h.Identity, latest)
	} else {
		previous, err = gotestrunner.ReadReview(a.baseline)
		switch {
		case err != nil:
			decision.Reason = "unreadable or invalid baseline file"
		case previous.Dirty:
			decision.Reason = "the base checkout had uncommitted changes"
		default:
			decision.Reason = previous.Identity.Mismatch(g.commit, &h.Identity)
		}
	}
	if decision.Reason != "" {
		return
	}
	// Compute source hashes only once, and only after finding a base.
	// A cold cache need not load the package graph a second time.
	if latest != nil {
		h.Local, decision.Reason = localProjection(dir, latest, &h.Identity)
		if decision.Reason != "" {
			return
		}
		if !currentReview(&latest.Record, &h.Identity) {
			decision.Reason = "head inputs changed or cannot be verified"
			return
		}
	}
	gotestaudit.AddBaseline(doc, base, head, previous, h)
}

func recentReview(rec *protocol.RunRecord) bool {
	age := time.Since(rec.Time)
	return !rec.Imported && age >= 0 && age <= gotestrunner.HistoryAge
}

// Filter the small manifests first. Only the newest applicable head can
// stand for today's source. In particular a failed run cannot be hidden
// by reaching back to a green one.
func localHead(history []gotestrunner.KeptRun, head *gotestaudit.Record, revision string) *gotestrunner.KeptRun {
	wanted := map[string]bool{}
	for i := range head.Packages {
		p := &head.Packages[i]
		if len(p.Suites) != 0 {
			wanted[p.Path] = true
		}
	}
	for i := range history {
		k := &history[i]
		r := &k.Record
		if !recentReview(r) || r.Manifest.Commit != revision || !slices.ContainsFunc(r.Result.Suites, func(s protocol.SuiteScope) bool { return wanted[s.Package] }) {
			continue
		}
		return k
	}
	return nil
}

func currentReview(r *protocol.RunRecord, id *gotestrunner.ReviewIdentity) bool {
	hashes, err := currentHashes(context.Background(), id.Packages, r.Manifest.Build)
	if err != nil {
		return false
	}
	matched := map[string]bool{}
	for i := range r.Packages {
		p := &r.Packages[i]
		if p.InputHash != "" && hashes[p.Package] == p.InputHash && p.Verdict == "pass" && !p.Narrowed {
			matched[p.Package] = true
		}
	}
	for _, p := range id.Packages {
		if !matched[p] {
			return false
		}
	}
	return true
}

func localBase(dir string, history []gotestrunner.KeptRun, commit string, head *gotestrunner.ReviewIdentity, latest *gotestrunner.KeptRun) (*gotestrunner.ReviewBaseline, string) {
	reason := "no clean local baseline at the requested commit"
	for i := range history {
		k := &history[i]
		rec := &k.Record
		if k == latest || rec.Manifest.Commit != commit || !recentReview(rec) || rec.Manifest.Dirty == nil || *rec.Manifest.Dirty {
			continue
		}
		id, why := gotestrunner.ReviewRun(&rec.Manifest, &rec.Result, true)
		if why == "" {
			why = id.Mismatch(commit, head)
		}
		if why == "" {
			var b *gotestrunner.ReviewBaseline
			b, why = localProjection(dir, k, &id)
			if why == "" {
				return b, ""
			}
		}
		reason = why
	}
	return nil, reason
}

func localProjection(dir string, k *gotestrunner.KeptRun, id *gotestrunner.ReviewIdentity) (*gotestrunner.ReviewBaseline, string) {
	if dir == "" {
		return nil, "run history unavailable"
	}
	b, err := gotestrunner.ReadKeptReview(dir, k)
	rec := &k.Record
	if err != nil || b.Dirty != *rec.Manifest.Dirty || b.Identity.Mismatch(id.Commit, id) != "" ||
		!slices.Equal(b.Suites, rec.Result.Suites) || b.Passed != rec.Result.Behaviors.Passed || len(b.Cases) != rec.Result.Tests.Passed+rec.Result.Tests.Skipped {
		return nil, "missing or invalid local baseline"
	}
	return b, ""
}
