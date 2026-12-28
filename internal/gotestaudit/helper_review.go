package gotestaudit

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/internal/unidiff"
)

// HelperReview is an advisory source edit and the test behaviors that may
// call the helper. MeasuredLosses refers to the observed declines in the
// runtime comparison. A static call path alone does not prove execution.
type HelperReview struct {
	ID              string         `json:"id"`
	Package         string         `json:"package"`
	Module          string         `json:"module,omitempty"`
	Helper          string         `json:"helper"`
	External        bool           `json:"external"`
	Base            Location       `json:"base"`
	Head            Location       `json:"head"`
	Diff            string         `json:"diff"`
	PossibleCallers []HelperCaller `json:"possibleCallers"`
	MeasuredLosses  []Selector     `json:"measuredLosses,omitempty"`
}

type helperKey struct {
	pkg, name string
	external  bool
}

func compareHelpers(d *Document, base, head *Record) {
	baseHasHelpers, headHasHelpers := slices.Contains(base.Notes, HelperNote), slices.Contains(head.Notes, HelperNote)
	if !baseHasHelpers || !headHasHelpers {
		if baseHasHelpers != headHasHelpers {
			d.Notes = append(d.Notes, "helper edits were not compared because one record lacks helper declarations")
		}
		return
	}
	bases := map[helperKey]*HelperRecord{}
	for _, p := range base.Packages {
		for i := range p.Helpers {
			h := &p.Helpers[i]
			bases[helperKey{p.Path, h.Name, h.External}] = h
		}
	}
	for _, p := range head.Packages {
		for i := range p.Helpers {
			h := &p.Helpers[i]
			b := bases[helperKey{p.Path, h.Name, h.External}]
			if b == nil || b.Hash == h.Hash {
				continue
			}
			d.HelperReviews = append(d.HelperReviews, HelperReview{
				ID:              stableID(p.Path, h.Name, helperVariant(h.External)),
				Package:         p.Path,
				Module:          p.Module,
				Helper:          h.Name,
				External:        h.External,
				Base:            b.Location,
				Head:            h.Location,
				Diff:            unidiff.DiffAt("a/"+b.File, "b/"+h.File, []byte(b.Source), []byte(h.Source), b.Line-1, h.Line-1),
				PossibleCallers: mergeHelperCallers(b.Callers, h.Callers),
			})
		}
	}
	slices.SortFunc(d.HelperReviews, func(a, b HelperReview) int {
		return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Helper, b.Helper), compareBool(a.External, b.External))
	})
}

func mergeHelperCallers(base, head []HelperCaller) []HelperCaller {
	out := slices.Concat(head, base)
	for i := len(head); i < len(out); i++ {
		out[i].BaseOnly = true
	}
	slices.SortStableFunc(out, func(a, b HelperCaller) int { return cmp.Compare(a.Test, b.Test) })
	n := 0
	for _, caller := range out {
		if n > 0 && out[n-1].Test == caller.Test {
			out[n-1].Descendants = out[n-1].Descendants || caller.Descendants
			continue
		}
		out[n] = caller
		n++
	}
	return out[:n]
}

// RunnableCaller returns a caller the head still declares and does not
// statically exclude.
func (h *HelperReview) RunnableCaller() *HelperCaller {
	for i := range h.PossibleCallers {
		c := &h.PossibleCallers[i]
		if !c.BaseOnly && !c.Excluded {
			return c
		}
	}
	return nil
}

func helperVariant(external bool) string {
	if external {
		return "external"
	}
	return "internal"
}

func helperPlace(loc Location) string {
	return fmt.Sprintf("%s:%d", loc.File, loc.Line)
}

type helperCallerKey struct {
	pkg, test string
	external  bool
}

// Associate a measured decline only when a single changed helper is a
// candidate. The comparison counts assertions per behavior, not by helper.
func linkHelperLosses(d *Document) {
	if d.RuntimeComparison == nil || len(d.HelperReviews) == 0 {
		return
	}
	exact := map[helperCallerKey][]*HelperReview{}
	ancestors := map[helperCallerKey][]*HelperReview{}
	for i := range d.HelperReviews {
		review := &d.HelperReviews[i]
		for _, caller := range review.PossibleCallers {
			key := helperCallerKey{review.Package, caller.Test, review.External}
			exact[key] = append(exact[key], review)
			if caller.Descendants {
				ancestors[key] = append(ancestors[key], review)
			}
		}
	}
	for i := range d.RuntimeComparison.Declines {
		loss := &d.RuntimeComparison.Declines[i]
		key := helperCallerKey{loss.Package, loss.Test, loss.External}
		candidates := map[*HelperReview]bool{}
		for _, review := range exact[key] {
			candidates[review] = true
		}
		for i := strings.LastIndexByte(key.test, '/'); i >= 0; i = strings.LastIndexByte(key.test, '/') {
			key.test = key.test[:i]
			for _, review := range ancestors[key] {
				candidates[review] = true
			}
		}
		if len(candidates) != 1 {
			continue
		}
		for match := range candidates {
			match.MeasuredLosses = append(match.MeasuredLosses, loss.Selector)
			loss.HelperReview = match.ID
		}
	}
}

func helperReviewText(d *Document, h *HelperReview) string {
	measured := ""
	if n := len(h.MeasuredLosses); n > 0 {
		measured = fmt.Sprintf(", %d measured assertion decline%s", n, plural(n))
	}
	n := len(h.PossibleCallers)
	return fmt.Sprintf("%s in %s (%s), %s → %s, %d possible caller%s%s",
		h.Helper, shortPackage(d, h.Package), helperVariant(h.External), helperPlace(h.Base), helperPlace(h.Head), n, plural(n), measured)
}

func reviewsByID(d *Document) map[string][]*AssertionDecline {
	declines := map[string][]*AssertionDecline{}
	if d.RuntimeComparison != nil {
		for i := range d.RuntimeComparison.Declines {
			row := &d.RuntimeComparison.Declines[i]
			if row.HelperReview != "" {
				declines[row.HelperReview] = append(declines[row.HelperReview], row)
			}
		}
	}
	return declines
}

func helperLossText(loss *AssertionDecline) string {
	return fmt.Sprintf("%s, assertions %d → %d", loss.Test, loss.Base, loss.Head)
}

func helperCallerText(c HelperCaller) string {
	if c.BaseOnly {
		return c.Test + " (base only)"
	}
	if c.Excluded {
		return c.Test + " (excluded)"
	}
	return c.Test
}

func writeHelperReviews(w io.Writer, d *Document, verbose bool) {
	if len(d.HelperReviews) == 0 {
		return
	}
	fmt.Fprint(w, "\nhelper reviews (advisory):\n")
	declines := reviewsByID(d)
	for i := range d.HelperReviews {
		h := &d.HelperReviews[i]
		fmt.Fprintf(w, "  %s\n", helperReviewText(d, h))
		for line := range strings.Lines(h.Diff) {
			fmt.Fprintf(w, "    %s", line)
		}
		rows := declines[h.ID]
		if !verbose {
			if len(rows) > 0 {
				fmt.Fprintf(w, "    measured: %s\n", helperLossText(rows[0]))
			} else if len(h.PossibleCallers) > 0 {
				fmt.Fprintf(w, "    possible caller: %s\n", helperCallerText(h.PossibleCallers[0]))
			}
			if len(h.PossibleCallers) > 1 || len(rows) > 1 {
				fmt.Fprintln(w, "    -v lists every caller and measured decline")
			}
			continue
		}
		for _, caller := range h.PossibleCallers {
			fmt.Fprintf(w, "    possible caller: %s\n", helperCallerText(caller))
		}
		for _, loss := range rows {
			fmt.Fprintf(w, "    measured: %s\n", helperLossText(loss))
		}
	}
}

func writeHelperReviewsMarkdown(w io.Writer, d *Document) {
	if len(d.HelperReviews) == 0 {
		return
	}
	fmt.Fprint(w, "\n#### Helper reviews (advisory)\n")
	declines := reviewsByID(d)
	for i := range d.HelperReviews {
		h := &d.HelperReviews[i]
		fmt.Fprintf(w, "\n%s\n\n", gotestspec.EscapeLabel(helperReviewText(d, h)))
		for line := range strings.Lines(h.Diff) {
			fmt.Fprintf(w, "    %s", line)
		}
		rows := declines[h.ID]
		if len(rows) > 0 {
			fmt.Fprintf(w, "\nMeasured: %s\n", gotestspec.EscapeLabel(helperLossText(rows[0])))
		}
		fmt.Fprint(w, "\n<details>\n<summary>Possible callers and measured declines</summary>\n\n")
		for _, caller := range h.PossibleCallers {
			fmt.Fprintf(w, "- Possible caller: %s\n", gotestspec.EscapeLabel(helperCallerText(caller)))
		}
		for _, loss := range rows {
			fmt.Fprintf(w, "- Measured: %s\n", gotestspec.EscapeLabel(helperLossText(loss)))
		}
		fmt.Fprint(w, "\n</details>\n")
	}
}
