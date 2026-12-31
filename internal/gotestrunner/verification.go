package gotestrunner

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/mvrahden/go-test/internal/protocol"
)

// verification interprets a user selection once, across all processes. A
// generated wrapper and a prefix reached only to discover more children are
// never proof that the requested behavior completed.
type verification struct {
	filter           nameFilter
	strict           bool
	legacyExact      bool
	legacySkip       nameFilter
	legacyRuntime    map[string]bool
	matched, skipped bool
	result           *protocol.SelectionResult
}

func (v *verification) init(cfg *PipelineConfig, flags *ParsedFlags, overlay *OverlayResult) {
	if flags.UserRunFilter == "" {
		return
	}
	filter, err := parseNameFilter(flags.UserRunFilter, "-run")
	if err != nil {
		return
	} // The binary diagnoses an invalid expression.
	v.filter = filter
	v.result = &protocol.SelectionResult{Pattern: flags.UserRunFilter}
	if len(cfg.Exact) > 0 {
		v.legacyExact = len(overlay.legacyRuntime) > 0
		v.result.Targets = make(map[string]string, len(cfg.Exact))
		for _, target := range cfg.Exact {
			v.result.Targets[target] = "missing"
		}
	}
	v.strict = flags.UserRunFilter != "^$" && cfg.Only == nil && !cfg.Focused &&
		len(cfg.Groups)+len(cfg.SkipGroups) == 0 &&
		!mayRunNothing(stripFlag(StripRunFilter(cfg.GoTestArgs), "-skip"), flags.RunFlags) &&
		!asksUsage(cfg.GoTestArgs) && (cfg.Manifest == nil || cfg.Manifest.Changed == nil)
	if flags.UserSkipFilter != "" && len(overlay.legacyRuntime) > 0 {
		v.legacyRuntime = overlay.legacyRuntime
		v.legacySkip, _ = parseNameFilter(flags.UserSkipFilter, "-skip")
	}
	if v.strict && flags.UserSkipFilter != "" {
		skip, err := parseNameFilter(flags.UserSkipFilter, "-skip")
		if err == nil {
			v.strict = !filter.overlaps(skip, overlay.Declared.Tests) &&
				!filter.overlaps(skip, overlay.twinTests) &&
				!filter.overlaps(skip, overlay.Declared.Fuzz)
		}
	}
}

// Only an exclusion that can reach a requested unit may explain an
// empty run. Dynamic descendants are unknown until the method runs.
func (f nameFilter) overlaps(skip nameFilter, units []CensusCase) bool {
	for _, unit := range units {
		levels := strings.Split(unit.Path, "/")
		for _, run := range f.alts {
			if !matchesSharedLevels(run, levels) {
				continue
			}
			for _, exclude := range skip.alts {
				if matchesSharedLevels(exclude, levels) && compatibleChildren(run, exclude, len(levels)) {
					return true
				}
			}
		}
	}
	return false
}

// traversal is true only for successful infrastructure or incomplete name
// matches. A complete alternative anywhere suffices. Failures are retained.
func (v *verification) traversal(test string) bool {
	if !strings.Contains(test, "/") && strings.HasPrefix(test, "Test") && strings.HasSuffix(test, protocol.SuffixTestSuite) {
		return true
	}
	return v.result != nil && !v.filter.matches(test, false)
}

// matches allows a shorter prefix only while planning. Verification
// requires one whole alternative, even when a different one is partial.
func (f nameFilter) matches(test string, prefix bool) bool {
	levels := strings.Split(test, "/")
	for _, alt := range f.alts {
		if (prefix || len(alt) <= len(levels)) && matchesSharedLevels(alt, levels) {
			return true
		}
	}
	return false
}

func matchesSharedLevels(alt []*regexp.Regexp, levels []string) bool {
	for i, re := range alt[:min(len(alt), len(levels))] {
		if !re.MatchString(levels[i]) {
			return false
		}
	}
	return true
}

// Beyond a declared method or fuzz target we have no inventory. Require
// evidence of overlap at each shared dynamic level. Unrelated patterns
// and unknown regex intersections leave verification strict.
func compatibleChildren(run, skip []*regexp.Regexp, depth int) bool {
	for i := depth; i < min(len(run), len(skip)); i++ {
		a, b := run[i], skip[i]
		if a.String() != b.String() && !coversLevel(a, b) && !coversLevel(b, a) {
			return false
		}
	}
	return true
}

func coversLevel(pattern, other *regexp.Regexp) bool {
	switch pattern.String() {
	case "", ".", ".*", "^.*$":
		return true
	}
	literal, ok := other.LiteralPrefix()
	return ok && pattern.MatchString(literal)
}

func (v *verification) observe(test, action string) {
	if v == nil || v.result == nil {
		return
	}
	// Only observed verdicts can satisfy a request. Scope entries and
	// synthetic exclusions carry no execution evidence.
	if action == "pass" {
		v.matched = true
	}
	if action == "skip" && v.filter.matches(test, true) {
		v.skipped = true
	}
	if old, ok := v.result.Targets[test]; ok {
		if old != "missing" {
			action = "ambiguous"
		}
		v.result.Targets[test] = action
	}
}

// finish applies policy after all failure sources, including teardown. A
// selection error never replaces a real failure or an interruption.
func (v *verification) finish(c *OutputCollector, result *PipelineResult) {
	if v.result == nil {
		return
	}
	judged, _ := c.judged()
	if judged == nil {
		return
	}
	b := judged.Behaviors
	if b == nil && !c.noBehaviors {
		b = &protocol.Tally{}
		if c.mode == RunBatchText {
			c.behaviors = b
		}
	}
	var reason string
	switch {
	case result.ExitCode != 0:
		v.result.Status = "failed"
	case v.legacyExact:
		v.result.Status = "incomplete"
		for path := range v.result.Targets {
			v.result.Targets[path] = "unsupported"
		}
		reason = "incomplete exact selection: upgrade the gotest runtime to a release supporting --exact"
	case len(v.result.Targets) > 0:
		v.result.Status = "matched"
		for _, path := range slices.Sorted(maps.Keys(v.result.Targets)) {
			status := v.result.Targets[path]
			if status != "pass" {
				v.result.Status = "incomplete"
				reason += " " + path + " (" + status + ")"
			}
		}
		if reason != "" {
			reason = "incomplete exact selection:" + reason
		}
	case b == nil:
		v.result.Status = "unknown"
		if v.strict {
			reason = "selection cannot be verified for -run " + v.result.Pattern
		}
	case v.matched:
		v.result.Status = "matched"
	case v.skipped:
		v.result.Status = "skipped"
	case !v.strict:
		v.result.Status = "empty"
	default:
		v.result.Status = "no-match"
		reason = fmt.Sprintf("NO MATCH: no behavior matched -run %q", v.result.Pattern)
	}
	if c.starts != nil && c.starts.run != nil {
		r := c.starts.run
		r.mu.Lock()
		r.selection = v.result
		r.mu.Unlock()
	}
	if reason != "" {
		result.ExitCode = 2
		c.reportFailure("FAIL: %s\n", reason)
		c.bookRunFailure("gotest selection", reason)
	}
}
