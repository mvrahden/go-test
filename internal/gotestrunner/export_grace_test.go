package gotestrunner

import "time"

// ExportTeardownReport is the teardown budget a process reports.
type ExportTeardownReport = teardownReport

// ExportReport records budget on r as a process reports it.
func ExportReport(r *ExportTeardownReport, budget time.Duration) { r.note(budget, false) }

// ExportAwaitGrace begins a grace now, following r with fallback until r
// holds a budget, and waits it out for done.
func ExportAwaitGrace(r *ExportTeardownReport, fallback time.Duration, done <-chan struct{}) (expired bool, given time.Duration) {
	g := &grace{began: time.Now(), report: r, fallback: func() time.Duration { return fallback }}
	return g.wait(done)
}
