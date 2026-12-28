package gotestspec

import (
	"fmt"
	"html"
	"io"
	"strings"
	"time"
)

type failure struct {
	Package  string
	Display  []string
	Duration time.Duration
	Output   []string
}

func collectFailures(packages []*Package) []failure {
	var failures []failure
	for _, pkg := range packages {
		for _, node := range pkg.Nodes {
			collectFailedLeaves(pkg.Path, node, nil, &failures)
		}
	}
	return failures
}

func collectFailedLeaves(pkgPath string, n *Node, display []string, out *[]failure) {
	cur := append(append([]string(nil), display...), n.pathName())

	if n.Status == StatusFail && (len(n.Children) == 0 || hasOwnDiagnostic(n) || failedOnItsOwn(n)) {
		d := make([]string, len(cur))
		copy(d, cur)
		*out = append(*out, failure{
			Package:  pkgPath,
			Display:  d,
			Duration: EffectiveDuration(n),
			Output:   n.Output,
		})
	}

	for _, child := range n.Children {
		collectFailedLeaves(pkgPath, child, cur, out)
	}
}

// vacuousLeaf is a leaf that passed without an assertion, named by its
// package and display path.
type vacuousLeaf struct {
	Package string
	Display []string
}

func collectVacuous(packages []*Package) []vacuousLeaf {
	var out []vacuousLeaf
	var walk func(pkg string, n *Node, display []string)
	walk = func(pkg string, n *Node, display []string) {
		cur := append(append([]string(nil), display...), n.pathName())
		if n.Vacuous() {
			out = append(out, vacuousLeaf{Package: pkg, Display: cur})
		}
		for _, c := range n.Children {
			walk(pkg, c, cur)
		}
	}
	for _, pkg := range packages {
		for _, n := range pkg.Nodes {
			walk(pkg.Path, n, nil)
		}
	}
	return out
}

// renderVacuous lists the vacuous leaves, one line each.
func renderVacuous(w io.Writer, leaves []vacuousLeaf, c colors) { //nolint:gocritic // hugeParam: as renderSummary
	for _, v := range leaves {
		fmt.Fprintf(w, "%sVACUOUS%s  %s%s%s %s — passed without an assertion\n",
			c.yellow, c.reset, c.dim, v.Package, c.reset, strings.Join(v.Display, " / "))
	}
}

type packageDiagnostic struct {
	Package string
	Output  []string
}

func collectPackageDiagnostics(packages []*Package) []packageDiagnostic {
	var diags []packageDiagnostic
	for _, pkg := range packages {
		if pkg.Status != StatusFail || len(pkg.Output) == 0 {
			continue
		}
		diags = append(diags, packageDiagnostic{
			Package: pkg.Path,
			Output:  pkg.Output,
		})
	}
	return diags
}

// effectiveDuration prefers a wall clock the caller measured itself, because
// that one also covers compiling: the event stream only starts once the first
// test does. Without it, the union of what the packages occupied is the closest
// the stream can get.
func totalDuration(packages []*Package) time.Duration {
	return TotalDuration(packages)
}

func effectiveDuration(cfg *renderConfig, packages []*Package) time.Duration {
	if cfg.elapsed > 0 {
		return cfg.elapsed
	}
	return totalDuration(packages)
}

// passedPhrase is a headline without failures: the tests that passed and,
// beside them, those skipped and not run. clean is true when every test passed.
func passedPhrase(s Stats) (phrase string, clean bool) { //nolint:gocritic // hugeParam: as renderSummary
	rest := otherCounts(s, false)
	switch {
	case s.Passed > 0:
		return strings.Join(append([]string{countNoun(s.Passed, "test passed", "tests passed")}, rest...), ", "), len(rest) == 0
	case len(rest) > 0:
		return "No tests passed: " + strings.Join(rest, ", "), false
	default:
		return "No tests ran", false
	}
}

// failedPhrase is the headline of a run with failed tests: their count, then
// the passed, skipped and not-run counts that are not zero.
func failedPhrase(s Stats) string { //nolint:gocritic // hugeParam: as renderSummary
	return strings.Join(append([]string{countNoun(s.Failed, "test failed", "tests failed")}, otherCounts(s, true)...), ", ")
}

func otherCounts(s Stats, withPassed bool) []string { //nolint:gocritic // hugeParam: as renderSummary
	var parts []string
	if withPassed && s.Passed > 0 {
		parts = append(parts, fmt.Sprintf("%d passed", s.Passed))
	}
	if s.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", s.Skipped))
	}
	if s.NotRun > 0 {
		parts = append(parts, fmt.Sprintf("%d not run", s.NotRun))
	}
	if s.Vacuous > 0 {
		parts = append(parts, fmt.Sprintf("%d vacuous", s.Vacuous))
	}
	return parts
}

// runFailedPhrase is the headline of a run that failed with no failed test
// or package: its exit code, then the counts that are not zero.
func runFailedPhrase(code int, s Stats) string { //nolint:gocritic // hugeParam: as renderSummary
	phrase := fmt.Sprintf("Run failed with exit %d, no test failed", code)
	if counts := otherCounts(s, true); len(counts) > 0 {
		phrase += ": " + strings.Join(counts, ", ")
	}
	return phrase
}

// greenPhrase is the headline of a run in which no test and no package
// failed: passedPhrase, or runFailedPhrase when the run still ended with
// another exit code than 0, which runFailed reports.
func greenPhrase(run *RunInfo, s Stats) (phrase string, clean, runFailed bool) { //nolint:gocritic // hugeParam: as renderSummary
	if code, ok := run.failed(); ok {
		return runFailedPhrase(code, s), false, true
	}
	phrase, clean = passedPhrase(s)
	return phrase, clean, false
}

func RenderSummary(w io.Writer, packages []*Package, opts ...RenderOption) {
	cfg := renderConfig{color: true}
	for _, o := range opts {
		o(&cfg)
	}
	c := ansiColors
	if !cfg.color {
		c = noColors
	}

	stats := CollectStats(packages)
	failures := collectFailures(packages)
	diags := collectPackageDiagnostics(packages)

	// A package-level failure without diagnostics still forbids the all-green
	// summary: the verdict is the package status, not the presence of output.
	passed, _ := passedPhrase(stats)
	passedColor := c.green
	if stats.Passed == 0 {
		passedColor = c.yellow
	}
	if len(failures) == 0 && len(diags) == 0 && stats.FailedPackages == 0 {
		headline, _, runFailed := greenPhrase(cfg.run, stats)
		if runFailed {
			passedColor = c.red
		}
		fmt.Fprintf(w, "%s%s%s (%s)\n",
			passedColor, headline, c.reset,
			formatDuration(effectiveDuration(&cfg, packages)))
		renderVacuous(w, collectVacuous(packages), c)
		renderStale(w, packages, c)
		RenderSuiteScopes(w, cfg.suites, false)
		renderReuse(w, packages, false)
		renderGroups(w, cfg.groups, c)
		if cfg.coverage != nil {
			fmt.Fprintf(w, "%sCoverage: %.1f%%%s\n", c.dim, cfg.coverage.Total, c.reset)
		}
		renderBenchDeltaTable(w, cfg.benchDeltas, c)
		return
	}

	if len(failures) > 0 {
		fmt.Fprintf(w, "%s%s%s\n", c.red, failedPhrase(stats), c.reset)

		for _, f := range failures {
			fmt.Fprintln(w)
			displayPath := strings.Join(f.Display, " / ")
			fmt.Fprintf(w, "%sFAIL%s  %s%s%s %s (%s)\n",
				c.red, c.reset,
				c.dim, f.Package, c.reset,
				displayPath,
				formatDuration(f.Duration))

			lines := filterOutput(f.Output)
			if len(lines) == 0 {
				lines = []string{noDiagnosticNote}
			}
			for _, line := range lines {
				fmt.Fprintf(w, "      %s%s%s\n", c.red, line, c.reset)
			}
		}
	} else {
		fmt.Fprintf(w, "%s%s%s — %spackage failure detected%s\n",
			passedColor, passed, c.reset, c.red, c.reset)
	}

	for _, d := range diags {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "%sFAIL%s  %s%s%s\n",
			c.red, c.reset, c.dim, d.Package, c.reset)
		for _, line := range filterOutput(d.Output) {
			fmt.Fprintf(w, "      %s%s%s\n", c.red, line, c.reset)
		}
	}
	if vacuous := collectVacuous(packages); len(vacuous) > 0 {
		fmt.Fprintln(w)
		renderVacuous(w, vacuous, c)
	}
	renderStale(w, packages, c)
	RenderSuiteScopes(w, cfg.suites, false)
	renderReuse(w, packages, false)

	fmt.Fprintln(w)
	renderGroups(w, cfg.groups, c)
	if cfg.coverage != nil {
		fmt.Fprintf(w, "%sCoverage: %.1f%%%s\n", c.dim, cfg.coverage.Total, c.reset)
	}
	renderBenchDeltaTable(w, cfg.benchDeltas, c)
	renderSummary(w, stats, c)
}

// WithNotes puts each note under the Markdown summary's headline, which then
// does not say All.
func WithNotes(notes ...string) RenderOption {
	return func(c *renderConfig) { c.notes = append(c.notes, notes...) }
}

func renderMarkdownNotes(w io.Writer, notes []string) {
	for _, n := range notes {
		fmt.Fprintf(w, "\n> **Note:** %s\n", EscapeLabel(n))
	}
}

// renderMarkdownGroups lists one line per named group.
func renderMarkdownGroups(w io.Writer, groups []GroupRun) {
	if len(groups) == 0 {
		return
	}
	fmt.Fprintln(w)
	for _, g := range groups {
		fmt.Fprintf(w, "- %s\n", groupLine(g))
	}
	fmt.Fprintln(w)
}

// renderGroups prints one line per named group.
func renderGroups(w io.Writer, groups []GroupRun, c colors) { //nolint:gocritic // hugeParam: as renderSummary
	for _, g := range groups {
		fmt.Fprintf(w, "%s%s%s\n", c.dim, groupLine(g), c.reset)
	}
}

func RenderMarkdownSummary(w io.Writer, packages []*Package, opts ...RenderOption) {
	cfg := renderConfig{}
	for _, o := range opts {
		o(&cfg)
	}

	stats := CollectStats(packages)
	failures := collectFailures(packages)
	diags := collectPackageDiagnostics(packages)

	passed, _ := passedPhrase(stats)
	if len(failures) == 0 && len(diags) == 0 && stats.FailedPackages == 0 {
		headline, clean, _ := greenPhrase(cfg.run, stats)
		all := ""
		if clean && len(cfg.notes) == 0 {
			all = "All "
		}
		fmt.Fprintf(w, "### %s%s (%s)\n",
			all, headline, formatDuration(effectiveDuration(&cfg, packages)))
		renderMarkdownNotes(w, cfg.notes)
		renderMarkdownVacuous(w, collectVacuous(packages))
		renderMarkdownStale(w, packages)
		RenderSuiteScopes(w, cfg.suites, true)
		renderReuse(w, packages, true)
		renderMarkdownGroups(w, cfg.groups)
		if cfg.coverage != nil {
			renderMarkdownCoverage(w, cfg.coverage)
		}
		renderMarkdownBenchDeltaTable(w, cfg.benchDeltas)
		return
	}

	if len(failures) > 0 {
		fmt.Fprintf(w, "### %s\n", failedPhrase(stats))
	} else {
		fmt.Fprintf(w, "### %s — package failure detected\n", passed)
	}
	renderMarkdownNotes(w, cfg.notes)

	renderMarkdownFailures(w, failures)
	renderMarkdownVacuous(w, collectVacuous(packages))
	renderMarkdownStale(w, packages)
	RenderSuiteScopes(w, cfg.suites, true)
	renderReuse(w, packages, true)

	for _, d := range diags {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "<details>\n<summary><b>%s</b> — package-level failure</summary>\n\n",
			html.EscapeString(d.Package))
		lines := filterOutput(d.Output)
		for _, line := range lines {
			fmt.Fprintf(w, "    %s\n", line)
		}
		fmt.Fprintln(w)
		fmt.Fprintln(w, "</details>")
	}

	fmt.Fprintln(w)
	renderMarkdownGroups(w, cfg.groups)
	if cfg.coverage != nil {
		renderMarkdownCoverage(w, cfg.coverage)
	}

	renderMarkdownBenchDeltaTable(w, cfg.benchDeltas)

	fmt.Fprint(w, "---\n")
	var parts []string
	if stats.Suites > 0 {
		parts = append(parts, countNoun(stats.Suites, "suite", "suites"))
	}
	if stats.Behaviors > 0 {
		parts = append(parts, countNoun(stats.Behaviors, "behavior", "behaviors"))
	}
	if stats.Tests > 0 {
		parts = append(parts, countNoun(stats.Tests, "stdlib test", "stdlib tests"))
	}
	if len(parts) == 0 {
		parts = append(parts, "0 suites")
	}
	trailer := fmt.Sprintf("%d passed, %d failed, %d skipped", stats.Passed, stats.Failed, stats.Skipped)
	if stats.NotRun > 0 {
		trailer += fmt.Sprintf(", %d not run", stats.NotRun)
	}
	if stats.Vacuous > 0 {
		trailer += fmt.Sprintf(", %d vacuous", stats.Vacuous)
	}
	if stats.FailedPackages > 0 {
		trailer += ", " + countNoun(stats.FailedPackages, "failed package", "failed packages")
	}
	fmt.Fprintf(w, "%s: %s\n", strings.Join(parts, ", "), trailer)
}

// renderStale lists the packages whose verdict is stale.
func renderStale(w io.Writer, packages []*Package, c colors) { //nolint:gocritic // hugeParam: as renderSummary
	for _, pkg := range packages {
		if pkg.Freshness == FreshStale {
			fmt.Fprintf(w, "%sSTALE%s  %s%s%s — its inputs changed since the run\n", c.yellow, c.reset, c.dim, pkg.Path, c.reset)
		}
	}
}

// renderMarkdownStale lists the packages whose verdict is stale.
func renderMarkdownStale(w io.Writer, packages []*Package) {
	for _, pkg := range packages {
		if pkg.Freshness == FreshStale {
			fmt.Fprintf(w, "- **STALE** %s — its inputs changed since the run\n", EscapeLabel(pkg.Path))
		}
	}
}

// renderMarkdownVacuous lists the vacuous leaves.
func renderMarkdownVacuous(w io.Writer, leaves []vacuousLeaf) {
	if len(leaves) == 0 {
		return
	}
	fmt.Fprintln(w)
	for _, v := range leaves {
		path := make([]string, len(v.Display))
		for i, p := range v.Display {
			path[i] = EscapeLabel(p)
		}
		fmt.Fprintf(w, "- **VACUOUS** %s — %s — passed without an assertion\n", EscapeLabel(v.Package), strings.Join(path, " / "))
	}
}

// renderMarkdownFailures writes each failure as a <details> block. Names sit
// inside HTML, where Markdown is not parsed, so they are HTML-escaped.
func renderMarkdownFailures(w io.Writer, failures []failure) {
	for _, f := range failures {
		displayPath := strings.Join(f.Display, " / ")
		fmt.Fprintln(w)
		fmt.Fprintf(w, "<details>\n<summary><b>%s</b> — %s (%s)</summary>\n\n",
			html.EscapeString(f.Package), html.EscapeString(displayPath), formatDuration(f.Duration))

		lines := filterOutput(f.Output)
		if len(lines) == 0 {
			lines = []string{noDiagnosticNote}
		}
		for _, line := range lines {
			fmt.Fprintf(w, "    %s\n", line)
		}
		fmt.Fprintln(w)

		fmt.Fprintln(w, "</details>")
	}
}

// RenderMarkdownBenchSummary writes the job summary of a bench run: how many
// benchmarks ran, each one's results, the delta table when a baseline was
// compared, and the gate verdict when one was set. Benchmarks are not
// tests, so the test headline never appears here.
func RenderMarkdownBenchSummary(w io.Writer, packages []*Package, opts ...RenderOption) {
	cfg := renderConfig{}
	for _, o := range opts {
		o(&cfg)
	}

	stats := CollectStats(packages)
	failures := collectFailures(packages)
	dur := formatDuration(effectiveDuration(&cfg, packages))
	if len(failures) == 0 {
		fmt.Fprintf(w, "### %s ran (%s)\n", countNoun(stats.Benchmarks, "benchmark", "benchmarks"), dur)
	} else {
		fmt.Fprintf(w, "### %d of %d benchmarks failed (%s)\n", len(failures), stats.Benchmarks, dur)
		renderMarkdownFailures(w, failures)
	}

	for _, pkg := range packages {
		var rows []benchRow
		for _, n := range pkg.Nodes {
			collectBenchRows(n, n, &rows)
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n**%s**\n\n", EscapeMarkdown(pkg.Path))
		fmt.Fprintln(w, "| Benchmark | ns/op | B/op | allocs/op |")
		fmt.Fprintln(w, "|---|---|---|---|")
		for _, r := range rows {
			if r.node.Iterations == 0 {
				fmt.Fprintf(w, "| %s | — | — | — |\n", EscapeMarkdown(r.key))
				continue
			}
			fmt.Fprintf(w, "| %s | %s | %d | %d |\n",
				EscapeMarkdown(r.key), formatNs(r.node.NsPerOp), r.node.BytesPerOp, r.node.AllocsPerOp)
		}
	}

	if cfg.benchDeltas != nil {
		fmt.Fprintln(w)
		renderMarkdownBenchDeltaTable(w, cfg.benchDeltas)
	}
	if cfg.benchEnvWarning != "" {
		fmt.Fprintf(w, "\n**Warning:** %s\n", cfg.benchEnvWarning)
	}
	if g := cfg.benchGate; g != nil {
		if g.Breached {
			fmt.Fprintf(w, "**Bench gate breached:** %s +%.1f%% exceeds the %g%% gate\n", EscapeMarkdown(g.WorstKey), g.WorstPct, g.ThresholdPct)
		} else {
			fmt.Fprintf(w, "**Bench gate passed:** no regression above %g%%\n", g.ThresholdPct)
		}
	}
}

// benchRow pairs a benchmark leaf with the "Suite/Name" key the delta table
// uses, so the two tables read against each other.
type benchRow struct {
	key  string
	node *Node
}

// collectBenchRows gathers the benchmark leaves under n. top is the
// package-level ancestor whose name (minus "Benchmark") is the suite; a leaf
// that is itself top has no suite and is keyed by its own name.
func collectBenchRows(top, n *Node, out *[]benchRow) {
	if n.Kind == KindBenchmark && len(n.Children) == 0 {
		key := n.Name
		if n != top {
			key = strings.TrimPrefix(top.Name, "Benchmark") + "/" + n.Name
		}
		*out = append(*out, benchRow{key: key, node: n})
		return
	}
	for _, c := range n.Children {
		collectBenchRows(top, c, out)
	}
}

// renderMarkdownBenchDeltaTable renders deltas as a markdown table mirroring
// renderBenchDeltaTable's terminal columns. deltas is rendered as given —
// filtering significant-only vs. every row (-v) is the caller's
// responsibility (see WithBenchDeltas). A nil slice (WithBenchDeltas never
// called) no-ops; an empty-but-non-nil slice still prints the header (see
// renderBenchDeltaTable for why).
func renderMarkdownBenchDeltaTable(w io.Writer, deltas []BenchDelta) {
	if deltas == nil {
		return
	}
	fmt.Fprintln(w, "| Benchmark | old ns/op | new ns/op | Δ |")
	fmt.Fprintln(w, "|---|---|---|---|")
	for _, d := range deltas {
		sign := ""
		if d.PercentChange >= 0 {
			sign = "+"
		}
		fmt.Fprintf(w, "| %s | %.1f | %.1f | %s%.1f%%%s |\n",
			EscapeMarkdown(d.Key), d.OldNs, d.NewNs, sign, d.PercentChange, deltaMarks(d))
	}
	fmt.Fprintln(w)
}

func renderMarkdownCoverage(w io.Writer, report *CoverageReport) {
	fmt.Fprintf(w, "### Coverage: %.1f%%\n\n", report.Total)
	if len(report.Packages) > 1 {
		fmt.Fprintln(w, "| Package | Coverage |")
		fmt.Fprintln(w, "|---------|----------|")
		for _, pkg := range report.Packages {
			fmt.Fprintf(w, "| `%s` | %.1f%% |\n", pkg.Path, pkg.Percentage)
		}
		fmt.Fprintln(w)
	}
}
