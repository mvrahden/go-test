package gotestrunner

import (
	"context"
	"errors"
	"strings"

	"github.com/mvrahden/go-test/internal/control"
	"github.com/mvrahden/go-test/internal/protocol"
)

// recordScopes combines the run's selection with the receipts of the
// processes it started. Each name is recorded once even when the binary has
// two wrappers of that name or repeats the run under -count or -cpu.
func (c *OutputCollector) recordScopes(plan *RunPlan, sel selection, cfg *PipelineConfig, flags *ParsedFlags, stopped, setupErr error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	limited := scopeSelection(cfg, flags)
	filters := planFilters{}
	skip := filters.compile(sel.Skip)
	c.partial = make(map[string]bool)
	missing := make(map[CensusCase]bool, len(c.missing))
	for _, unit := range c.missing {
		wrapper, _, _ := strings.Cut(unit.Path, "/")
		missing[CensusCase{Pkg: unit.Pkg, Path: wrapper}] = true
	}
	for i := range plan.Packages {
		pkg := &plan.Packages[i]
		state := c.pkgs[pkg.Path]
		results := make(map[string]*SuiteResult)
		if state != nil {
			for j := range state.results {
				r := &state.results[j]
				results[r.Target.SuiteName] = r
			}
		}
		for j := range pkg.Suites {
			s := &pkg.Suites[j]
			if !s.Tests {
				continue
			}
			filter, eligible := limited, sel.Groups.selects(s.Group)
			run, selected := sel.runFilter(s.Package)
			switch {
			case !eligible:
				filter = "suite group selection"
			case sel.Only != nil && (!selected || run != ""):
				filter = "--failed selection"
			}
			r := results[s.TestFunc()]
			for _, name := range suiteFuncs(s.Name, s.Testless, s.FuzzNames()) {
				enters := eligible && selected && filters.compile(run).selects(name) && !skip.skips(name)
				notRun := missing[CensusCase{Pkg: pkg.Path, Path: name}]
				status, reason := wrapperScope(r, name, filter, enters, notRun, state, stopped, setupErr)
				c.scopes = append(c.scopes, protocol.SuiteScope{Package: pkg.Path, Test: name, Status: status, Reason: reason})
				if status != protocol.ScopeComplete {
					c.partial[pkg.Path] = true
				}
			}
		}
		for _, name := range pkg.Skipped {
			c.scopes = append(c.scopes, protocol.SuiteScope{
				Package: pkg.Path, Test: "Test" + name, Status: protocol.ScopeFiltered, Reason: "focus or exclusion",
			})
		}
	}
	if c.starts != nil && c.starts.run != nil {
		tally := c.starts.run
		tally.mu.Lock()
		tally.scopes = c.scopes
		tally.mu.Unlock()
	}
}

func scopeSelection(cfg *PipelineConfig, flags *ParsedFlags) string {
	switch {
	case flags.UserRunFilter != "":
		return "-run " + flags.UserRunFilter
	case flags.UserSkipFilter != "":
		return "-skip " + flags.UserSkipFilter
	case cfg.Focused:
		return "suite or method focus"
	case countsZero(cfg.GoTestArgs, flags.RunFlags):
		return "-count=0"
	case mayRunNothing(cfg.GoTestArgs, flags.RunFlags) || asksUsage(cfg.GoTestArgs):
		return "test selection flags"
	}
	return ""
}

func wrapperScope(r *SuiteResult, name, filter string, eligible, missing bool, state *pkgState, stopped, setupErr error) (status, reason string) {
	if !eligible {
		return protocol.ScopeFiltered, filter
	}
	if r == nil {
		switch {
		case state != nil && state.failedBuild != "":
			return protocol.ScopeIncomplete, "package build failed"
		case stopped != nil:
			return protocol.ScopeInterrupted, scopeStop(stopped)
		case setupErr != nil:
			return protocol.ScopeIncomplete, "fixture setup failed"
		default:
			return protocol.ScopeIncomplete, "wrapper did not start"
		}
	}
	switch {
	case r.DeadlineCut:
		return protocol.ScopeInterrupted, scopeStop(context.DeadlineExceeded)
	case r.CutShort || strings.HasPrefix(r.StoppedBy, "signal:"):
		return protocol.ScopeInterrupted, scopeStop(context.Canceled)
	case r.booked == "skip":
		return protocol.ScopeInterrupted, scopeStop(stopped)
	case r.booked == "fail":
		return protocol.ScopeIncomplete, "fixture setup prevented the wrapper from running"
	}
	fn := control.FuncID(name)
	ended, skipped, failed := false, false, false
	for _, line := range r.Ended {
		if line.Func != fn {
			continue
		}
		ended = true
		if line.Reason != "" {
			return protocol.ScopeGuarded, line.Reason
		}
		skipped = skipped || line.Ended == control.EndedSkipped
		failed = failed || line.Ended == control.EndedFailed
	}
	switch {
	case filter != "":
		return protocol.ScopeFiltered, filter
	case missing:
		return protocol.ScopeIncomplete, "a declared test did not run"
	case skipped:
		return protocol.ScopeIncomplete, "wrapper skipped"
	case failed || r.ExitCode != 0:
		return protocol.ScopeIncomplete, "suite process failed"
	case !ended:
		return protocol.ScopeUnknown, "no wrapper completion receipt"
	default:
		return protocol.ScopeComplete, ""
	}
}

func scopeStop(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "run deadline expired"
	}
	return "run stopped"
}
