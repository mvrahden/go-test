package gotestaudit

import (
	"fmt"
	"io"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestspec"
)

func writeRuntimeComparison(w io.Writer, d *Document, verbose, markdown bool) {
	r := d.RuntimeComparison
	if r == nil {
		return
	}
	if markdown {
		fmt.Fprint(w, "\n#### Runtime comparison (advisory)\n\n")
	} else {
		fmt.Fprint(w, "\nruntime comparison (advisory):\n")
	}
	if r.Reason != "" {
		runtimeLine(w, markdown, 0, "Unavailable: "+r.Reason)
		return
	}
	runtimeLine(w, markdown, 0, fmt.Sprintf("%d passing leaves compared for assertion counts. The base run reported %d passing behaviors and the head run reported %d.", r.Compared, r.BaselinePassed, r.HeadPassed))
	for i := range r.Declines {
		f := &r.Declines[i]
		if f.HelperReview != "" {
			continue
		}
		runtimeLine(w, markdown, 0, fmt.Sprintf("%s ran fewer assertions (%d → %d)", runtimeCaseText(d, &f.RuntimeCase), f.Base, f.Head))
	}
	for i := range r.Unavailable {
		if !verbose && i == groupAt {
			runtimeLine(w, markdown, 0, fmt.Sprintf("%d more unavailable comparisons. Use -v to list every reason.", len(r.Unavailable)-i))
			break
		}
		f := &r.Unavailable[i]
		side := ""
		if f.Side != "" {
			side = f.Side + " "
		}
		runtimeLine(w, markdown, 0, fmt.Sprintf("%s%s — %s", side, runtimeCaseText(d, &f.RuntimeCase), f.Reason))
	}
}

func runtimeCaseText(d *Document, c *RuntimeCase) string {
	name := shortPackage(d, c.Package) + " " + c.Test
	if c.External {
		name += " (external test package)"
	}
	return name
}

func runtimeLine(w io.Writer, markdown bool, indent int, line string) {
	if markdown {
		fmt.Fprintf(w, "%s- %s\n", strings.Repeat("  ", indent), gotestspec.EscapeLabel(line))
		return
	}
	fmt.Fprintf(w, "%s%s\n", strings.Repeat("  ", indent+1), line)
}
