package gotestaudit

import (
	"github.com/mvrahden/go-test/internal/gotestscenarios"
	"github.com/mvrahden/go-test/internal/gotestspec"
)

// HasRuntimeChanges reports whether the comparison identifies head cases
// worth locating, even when the source of the test method was unchanged.
func (d *Document) HasRuntimeChanges() bool {
	c := d.RuntimeComparison
	return c != nil && len(c.Declines)+len(c.Rows)+len(c.Moves) > 0
}

// RelatedScenarios reuses the already classified declarations in the working
// tree. Use the same binder as scenarios, including its treatment of nested
// Whens, ambiguous claims and exclusions. A link identifies a clause in the
// diff, never a claim that the scenario passed.
func RelatedScenarios(d *Document, head *Record, module string, specs []gotestscenarios.Spec) []ReviewScenario {
	type fileKey struct{ pkg, file string }
	affected := map[fileKey][]Location{}
	add := func(pkg string, loc Location) {
		key := fileKey{pkg, loc.File}
		affected[key] = append(affected[key], loc)
	}
	for i := range d.Behaviors {
		c := &d.Behaviors[i]
		if c.Head != nil {
			add(c.Package, c.Head.Location)
		}
	}
	for i := range d.HelperReviews {
		h := &d.HelperReviews[i]
		for _, caller := range h.PossibleCallers {
			if !caller.BaseOnly && !caller.Excluded {
				add(h.Package, caller.Location)
			}
		}
	}
	if c := d.RuntimeComparison; c != nil {
		addCase := func(v *RuntimeCase) {
			if v.Location != nil {
				add(v.Package, *v.Location)
			}
		}
		for i := range c.Declines {
			addCase(&c.Declines[i].RuntimeCase)
		}
		for i := range c.Rows {
			addCase(&c.Rows[i].Method)
		}
		for i := range c.Moves {
			addCase(&c.Moves[i].Head)
		}
	}
	if len(affected) == 0 {
		return nil
	}
	var tree []*gotestspec.Package
	for i := range head.Packages {
		p := &head.Packages[i]
		if p.Module != module {
			continue
		}
		pkg := &gotestspec.Package{Path: p.Path}
		for j := range p.Suites {
			if n := p.Suites[j].declaration; n != nil {
				pkg.Nodes = append(pkg.Nodes, n)
			}
		}
		tree = append(tree, pkg)
	}
	bound := gotestscenarios.Bind(specs, tree, &gotestscenarios.Options{Evidence: gotestscenarios.EvidenceNone})
	var out []ReviewScenario
scenarios:
	for i := range bound.Scenarios {
		s := &bound.Scenarios[i]
		for j := range s.Clauses {
			for _, place := range s.Clauses[j].Its {
				for _, loc := range affected[fileKey{place.Package, place.File}] {
					if loc.Line <= place.Line && place.Line <= loc.EndLine {
						out = append(out, ReviewScenario{Module: module, File: s.File, Line: s.Line, Title: s.Title})
						continue scenarios
					}
				}
			}
		}
	}
	return out
}
