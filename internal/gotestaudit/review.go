package gotestaudit

import (
	"fmt"
	"io"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestspec"
)

// Review is the short introduction shared by the terminal, CI and editor.
// Exit policy is decided separately, from the document's finding classes.
type Review struct {
	Checks   string `json:"checks"`
	Changes  string `json:"changes"`
	Evidence string `json:"evidence"`
	Next     string `json:"next"`
	Package  string `json:"package,omitempty"`
	Selector
	Rerun     string           `json:"rerun,omitempty"`
	Scenarios []ReviewScenario `json:"scenarios,omitempty"`
}

// ReviewScenario is a head spec location. URL is a link for Markdown readers.
type ReviewScenario struct {
	Module string `json:"module"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
}

// Summarize builds one review only after all requested checks have finished.
// A stream speaks for the run it captured, never for a local reuse decision.
func Summarize(d *Document) *Review {
	s := &d.Summary
	checks := []string{"source"}
	if s.Incomplete != 0 {
		checks[0] += fmt.Sprintf(" (%d incomplete)", s.Incomplete)
	}
	for i := range d.Streams {
		st := &d.Streams[i]
		note := st.Side + " stream"
		switch {
		case st.Run == nil || st.Run.ExitCode == nil:
			note += " (no closing result)"
		case *st.Run.ExitCode != 0:
			note += fmt.Sprintf(" (exit %d)", *st.Run.ExitCode)
		}
		if !st.Current {
			note += " (stale)"
		}
		checks = append(checks, note)
	}
	if d.Coverage != nil {
		checks = append(checks, fmt.Sprintf("coverage (%d unproven lines)", s.Unproven))
	}
	if m := s.Mutation; m != nil {
		checks = append(checks, fmt.Sprintf("mutation (%d survived)", m.Survived))
	}
	var changes []string
	count := func(n int, label string) {
		if n > 0 {
			changes = append(changes, fmt.Sprintf("%d %s", n, label))
		}
	}
	count(s.Weakenings, "weakening"+plural(s.Weakenings))
	count(s.Added, "added")
	count(s.Removed, "removed")
	count(s.Reworded, "reworded")
	count(s.Moved, "moved")
	count(s.Changed, "changed")
	if n := len(d.HelperReviews); n > 0 {
		changes = append(changes, fmt.Sprintf("%d helper edit%s", n, plural(n)))
	}
	evidence := "Runtime comparison unavailable (no streams supplied)"
	if r := d.RuntimeComparison; r != nil {
		if r.Reason != "" {
			evidence = "Runtime comparison unavailable (" + r.Reason + ")"
		} else {
			evidence = fmt.Sprintf("%d matched passing case%s compared", r.Compared, plural(r.Compared))
			if n := len(r.Unavailable); n > 0 {
				evidence += fmt.Sprintf(", %d comparisons unavailable (%s)", n, r.Unavailable[0].Reason)
			}
			if n := len(r.Declines); n > 0 {
				count(n, "case"+plural(n)+" with fewer assertions")
			}
			missing, added := 0, 0
			for i := range r.Rows {
				missing += len(r.Rows[i].Missing)
				added += len(r.Rows[i].New)
			}
			count(missing, "missing observed row"+plural(missing))
			count(added, "new observed row"+plural(added))
		}
	}
	if decision := d.Baseline; decision != nil {
		if decision.Reason != "" {
			evidence = "Runtime comparison unavailable (" + decision.Reason + ")"
		} else {
			evidence += " using " + decision.Origin + " baseline " + decision.Commit[:12]
		}
	}
	if len(changes) == 0 {
		changes = append(changes, "No changes in the compared behaviors")
	}
	review := &Review{Checks: strings.Join(checks, ", "), Changes: strings.Join(changes, ", "), Evidence: evidence}
	review.nextAction(d)
	return review
}

func (r *Review) focus(next, pkg string, selector Selector) {
	r.Next, r.Package, r.Selector = next, pkg, selector
}

func (r *Review) nextAction(d *Document) {
	if len(d.Incomplete) > 0 {
		r.Next = "Resolve the incomplete comparison before relying on this review."
		return
	}
	for i := range d.Evidence {
		e := &d.Evidence[i]
		if e.Current && e.Verdict == VerdictFail {
			r.focus("Investigate the failing behavior "+e.Test, e.Package, e.Selector)
			return
		}
	}
	if d.Summary.Failing > 0 {
		r.Next = "Inspect the failing run before judging the change."
		return
	}
	for i := range d.Findings {
		f := &d.Findings[i]
		if f.Weakens {
			r.Next = "Review " + f.Class + " for " + f.Subject
			if f.HeadLocation != nil && f.Class != ClassExcluded {
				r.Package, r.Selector = f.Package, f.Selector
			}
			return
		}
	}
	c := d.RuntimeComparison
	if c != nil && len(c.Rows) > 0 {
		row := &c.Rows[0]
		m := &row.Method
		r.focus("Check the observed rows of "+m.Test, m.Package, m.Selector)
		r.Rerun = m.Rerun
		return
	}
	if len(d.HelperReviews) > 0 {
		h := &d.HelperReviews[0]
		r.Next = "Inspect the change to " + h.Helper
		if c != nil && len(h.MeasuredLosses) > 0 {
			for i := range c.Declines {
				loss := &c.Declines[i]
				if loss.HelperReview == h.ID {
					r.Package, r.Selector, r.Rerun = loss.Package, loss.Selector, loss.Rerun
					return
				}
			}
		}
		if caller := h.RunnableCaller(); caller != nil {
			r.Package, r.Selector = h.Package, caller.Selector
		}
		return
	}
	if c != nil && len(c.Declines) > 0 {
		loss := &c.Declines[0]
		r.focus("Check why fewer assertions ran in "+loss.Test, loss.Package, loss.Selector)
		r.Rerun = loss.Rerun
		return
	}
	for i := range d.Evidence {
		e := &d.Evidence[i]
		if e.NeedsDecision && e.Run != "" {
			r.focus("Verify the evidence for "+e.Test, e.Package, e.Selector)
			return
		}
	}
	for i := range d.Behaviors {
		b := &d.Behaviors[i]
		if b.Head != nil && b.Run != "" {
			r.focus("Review the "+b.Change+" behavior "+b.Test, b.Package, b.Selector)
			return
		}
	}
	switch {
	case d.Summary.Unproven > 0 || d.Summary.NoCoverage > 0:
		r.Next = "Check the uncovered production changes."
	case d.Summary.Mutation != nil && d.Summary.Mutation.Survived > 0:
		r.Next = "Inspect the surviving mutants."
	case c == nil || c.Reason != "" || len(c.Unavailable) > 0:
		r.Next = "Supply complete, matching base and head runs to check executed cases."
	default:
		r.Next = "No review items in the compared cases."
	}
}

func writeReview(w io.Writer, r *Review, markdown bool) {
	if r == nil {
		return
	}
	line := func(label, value string) {
		if markdown {
			fmt.Fprintf(w, "- **%s** %s\n", label, gotestspec.EscapeLabel(value))
		} else {
			fmt.Fprintf(w, "  %-10s %s\n", label, value)
		}
	}
	fmt.Fprintln(w)
	line("Checks", r.Checks)
	line("Changes", r.Changes)
	line("Evidence", r.Evidence)
	line("Next", r.Next)
	if r.Rerun != "" {
		line("Rerun", r.Rerun)
	}
	const preview = 3
	for _, s := range r.Scenarios[:min(len(r.Scenarios), preview)] {
		where := fmt.Sprintf("%s:%d", s.File, s.Line)
		if markdown && s.URL != "" {
			fmt.Fprintf(w, "- **Scenario** [%s](<%s>) (%s)\n", gotestspec.EscapeLabel(s.Title), s.URL, gotestspec.EscapeLabel(where))
		} else {
			line("Scenario", s.Title+" ("+where+")")
		}
	}
	if n := len(r.Scenarios) - preview; n > 0 {
		line("Scenarios", fmt.Sprintf("%d more in the JSON report", n))
	}
	if markdown {
		fmt.Fprintln(w, "\n[Full audit](#full-audit)\n\n#### Full audit")
	}
}
