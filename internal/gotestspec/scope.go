package gotestspec

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/mvrahden/go-test/internal/protocol"
)

// SuiteScope is the scope as report documents represent it. Its fields
// follow the report's lower-case convention.
type SuiteScope struct {
	Package string `json:"package"`
	Test    string `json:"test"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
}

func (s SuiteScope) Text() string {
	line := fmt.Sprintf("Suite scope %s — %s %s", s.Status, s.Package, s.Test)
	if s.Reason != "" {
		line += " — " + s.Reason
	}
	return oneLine(line)
}

func ReportScopes(scopes []protocol.SuiteScope) []SuiteScope {
	var out []SuiteScope
	for _, scope := range scopes {
		out = append(out, SuiteScope(scope))
	}
	sortScopes(out)
	return out
}

// ScopesOf reads the terminal scope of a single run. Wrappers whose
// completion a stream cannot establish keep unknown scope.
func ScopesOf(events []TestEvent) []SuiteScope {
	var result []protocol.SuiteScope
	opened, closed := 0, 0
	for i := range events {
		ev := &events[i]
		if !isRunEvent(ev) {
			continue
		}
		if ev.Manifest != nil {
			opened++
		}
		if ev.Result != nil {
			closed++
			result = ev.Result.Suites
		}
	}
	if opened != 1 || closed != 1 {
		result = nil
	}
	out := ReportScopes(result)
	seen := make(map[[2]string]bool)
	for _, scope := range out {
		seen[[2]string{scope.Package, scope.Test}] = true
	}
	for i := range events {
		ev := &events[i]
		if ev.RunLevel || ev.Test == "" || ev.Package == "" || strings.Contains(ev.Test, "/") {
			continue
		}
		name, _, _ := strings.Cut(ev.Test, "#")
		if !strings.HasPrefix(name, "Test") || !strings.HasSuffix(name, protocol.SuffixTestSuite) {
			if _, _, fuzz := protocol.SplitFuzzWrapper(name); !fuzz {
				continue
			}
		}
		key := [2]string{ev.Package, name}
		if !seen[key] {
			seen[key] = true
			out = append(out, SuiteScope{Package: ev.Package, Test: name, Status: protocol.ScopeUnknown})
		}
	}
	sortScopes(out)
	return out
}

func sortScopes(scopes []SuiteScope) {
	slices.SortStableFunc(scopes, func(a, b SuiteScope) int {
		if a.Package != b.Package {
			return strings.Compare(a.Package, b.Package)
		}
		return strings.Compare(a.Test, b.Test)
	})
}

// WithSuiteScopes supplies scope from the run, including wrappers that had
// no verdict and so do not appear in the report's tree.
func WithSuiteScopes(scopes []SuiteScope) RenderOption {
	return func(c *renderConfig) { c.suites = scopes }
}

// A filtered view must not reveal the names of suites it left out.
// The unfiltered view also includes wrappers that never started.
func (c *renderConfig) visibleScopes(packages []*Package) []SuiteScope {
	if len(c.suites) == 0 || (c.only == nil && c.match == "" && len(c.hidden) == 0) {
		return c.suites
	}
	shown := make(map[[2]string]bool)
	for _, pkg := range packages {
		for _, node := range c.visible(pkg.Nodes) {
			shown[[2]string{pkg.Path, node.Name}] = true
		}
	}
	var scopes []SuiteScope
	for _, scope := range c.suites {
		if shown[[2]string{scope.Package, scope.Test}] {
			scopes = append(scopes, scope)
		}
	}
	return scopes
}

func RenderSuiteScopes(w io.Writer, scopes []SuiteScope, markdown bool) {
	if len(scopes) == 0 {
		return
	}
	if markdown {
		fmt.Fprintln(w)
	}
	for _, line := range ScopeLines(scopes) {
		renderEvidenceLine(w, line, markdown)
	}
}

// ScopeLines keeps routine successes compact on large runs. Each exception
// keeps its name and reason, and the JSON still lists every wrapper.
func ScopeLines(scopes []SuiteScope) []string {
	const preview = 5
	if len(scopes) == 1 && scopes[0].Status == protocol.ScopeComplete && scopes[0].Reason == "" {
		return []string{"Suite scope complete"}
	}
	var lines []string
	complete := 0
	for _, scope := range scopes {
		if len(scopes) > preview && scope.Status == protocol.ScopeComplete && scope.Reason == "" {
			complete++
			continue
		}
		lines = append(lines, scope.Text())
	}
	if complete > 0 {
		unit := "suites"
		if complete == 1 {
			unit = "suite"
		}
		lines = append(lines, fmt.Sprintf("Suite scope complete — %d %s", complete, unit))
	}
	return lines
}

func oneLine(line string) string {
	if strings.ContainsFunc(line, unicode.IsControl) {
		return strconv.Quote(line)
	}
	return line
}

func renderEvidenceLine(w io.Writer, line string, markdown bool) {
	if markdown {
		line = "- " + EscapeLabel(line)
	}
	fmt.Fprintln(w, line)
}
