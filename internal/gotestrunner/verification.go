package gotestrunner

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/mvrahden/go-test/internal/protocol"
)

// verification interprets a user selection once, across all processes. A
// generated wrapper and a prefix reached only to discover more children are
// never proof that the requested behavior completed.
type verification struct {
	filter nameFilter
	strict bool
	result *protocol.SelectionResult
}

func (v *verification) init(cfg *PipelineConfig, flags *ParsedFlags) {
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
		v.result.Targets = make(map[string]string, len(cfg.Exact))
		for _, target := range cfg.Exact {
			v.result.Targets[target] = "missing"
		}
	}
	v.strict = flags.UserRunFilter != "^$" && cfg.Only == nil && !cfg.Focused &&
		len(cfg.Groups)+len(cfg.SkipGroups) == 0 &&
		!mayRunNothing(StripRunFilter(cfg.GoTestArgs), flags.RunFlags) &&
		!asksUsage(cfg.GoTestArgs) && (cfg.Manifest == nil || cfg.Manifest.Changed == nil)
}

// traversal is true only for successful infrastructure or incomplete name
// matches. A complete alternative anywhere suffices. Failures are retained.
func (v *verification) traversal(test string) bool {
	if !strings.Contains(test, "/") && strings.HasPrefix(test, "Test") && strings.HasSuffix(test, protocol.SuffixTestSuite) {
		return true
	}
	if v.result == nil || inFuzz(test) {
		return false
	}
	levels := strings.Split(test, "/")
alternatives:
	for _, alt := range v.filter.alts {
		if len(alt) > len(levels) {
			continue
		}
		for i, re := range alt {
			if !re.MatchString(levels[i]) {
				continue alternatives
			}
		}
		return false
	}
	return true
}

func (v *verification) observe(test, action string) {
	if v == nil || v.result == nil {
		return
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
	case b.Passed > 0:
		v.result.Status = "matched"
	case b.Skipped > 0:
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
