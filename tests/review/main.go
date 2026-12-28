// Command review checks the controlled checkShape edit and formats historical
// source comparisons for replay.sh. Run it from the repository root.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/mvrahden/go-test/internal/gotestaudit"
)

func main() {
	var err error
	switch {
	case len(os.Args) == 4 && os.Args[1] == "row":
		err = row(os.Args[2], os.Args[3])
	case len(os.Args) == 3 && os.Args[1] == "measure":
		err = measure(os.Args[2])
	default:
		fmt.Fprintln(os.Stderr, "usage: go run ./tests/review measure DIR | row BASE HEAD")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func row(base, head string) error {
	var doc gotestaudit.Document
	if err := json.NewDecoder(os.Stdin).Decode(&doc); err != nil {
		return err
	}
	s := doc.Summary
	_, err := fmt.Printf("%.12s,%.12s,%d,%d,%d,%d,%d,%d,%d,%d\n", base, head,
		s.Added, s.Removed, s.Moved, s.Reworded, s.Changed, s.Weakenings, len(doc.HelperReviews), s.Incomplete)
	return err
}

func measure(dir string) error {
	evidence := []string{
		"--base-evidence=" + filepath.Join(dir, "base.jsonl"),
		"--evidence=" + filepath.Join(dir, "head.jsonl"),
	}
	fmt.Println("scope,pair,source_seconds,paired_seconds")
	if err := compare("discovery", evidence, "./tests/conformance/discovery"); err != nil {
		return err
	}
	return compare("workspace", evidence, "./...", "./examples/...")
}

// The warm-up pair is excluded. Alternate which run goes first thereafter.
func compare(scope string, evidence []string, patterns ...string) error {
	var samples [2][]float64
	for pair := 0; pair <= 6; pair++ {
		order := [2]int{0, 1}
		if pair > 0 && pair%2 == 0 {
			order = [2]int{1, 0}
		}
		for _, mode := range order {
			var flags []string
			if mode == 1 {
				flags = evidence
			}
			elapsed, err := audit(patterns, flags)
			if err != nil {
				return fmt.Errorf("%s pair %d: %w", scope, pair, err)
			}
			if pair > 0 {
				samples[mode] = append(samples[mode], elapsed.Seconds())
			}
		}
		if pair > 0 {
			fmt.Printf("%s,%d,%.3f,%.3f\n", scope, pair, samples[0][pair-1], samples[1][pair-1])
		}
	}
	fmt.Printf("%s,median,%.3f,%.3f\n", scope, median(samples[0]), median(samples[1]))
	return nil
}

func median(values []float64) float64 {
	slices.Sort(values)
	return (values[(len(values)-1)/2] + values[len(values)/2]) / 2
}

func audit(patterns, flags []string) (time.Duration, error) {
	cmd := exec.Command("go", "run", "./cmd/gotest", "audit", "--base=HEAD", "--format=json")
	cmd.Args = append(cmd.Args, flags...)
	cmd.Args = append(cmd.Args, patterns...)
	cmd.Stderr = os.Stderr
	start := time.Now()
	out, err := cmd.Output()
	elapsed := time.Since(start)
	if err != nil {
		return 0, err
	}
	var doc gotestaudit.Document
	if err := json.Unmarshal(out, &doc); err != nil {
		return 0, err
	}
	return elapsed, check(&doc, len(flags) > 0)
}

func check(doc *gotestaudit.Document, paired bool) error {
	if doc.Summary.Incomplete != 0 {
		return fmt.Errorf("incomplete source comparison")
	}
	h := doc.HelperReviews
	if len(h) != 1 || h[0].Helper != "checkShape" || len(h[0].PossibleCallers) != 52 {
		return fmt.Errorf("expected only the checkShape edit with 52 possible callers")
	}
	if !paired {
		return nil
	}
	r := doc.RuntimeComparison
	if r == nil || r.Reason != "" || r.BaselinePassed != 101 || r.HeadPassed != 101 {
		return fmt.Errorf("expected two comparable runs with 101 passing behaviors each")
	}
	lost := 0
	for i := range r.Declines {
		d := &r.Declines[i]
		lost += d.Base - d.Head
	}
	if len(h[0].MeasuredLosses) != 52 || lost != 56 {
		return fmt.Errorf("expected 52 callers with 56 fewer assertion executions, got %d and %d", len(h[0].MeasuredLosses), lost)
	}
	return nil
}
