package gotestrunner

import (
	"context"
	"sync"
	"time"
)

// teardownReport is the teardown budget a process last reported, and when
// that budget changed. Each change wakes every grace that follows it.
type teardownReport struct {
	mu      sync.Mutex
	budget  time.Duration
	at      time.Time
	changed chan struct{}
}

// note records budget; longest keeps the longest one reported instead. A
// budget that changes nothing is not a report: its time stays.
func (r *teardownReport) note(budget time.Duration, longest bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if budget <= 0 || budget == r.budget || longest && budget < r.budget {
		return
	}
	r.budget, r.at = budget, time.Now()
	if r.changed != nil {
		close(r.changed)
	}
	r.changed = make(chan struct{})
}

// load is the budget, zero before a report, when it changed, and what is
// closed at the next change.
func (r *teardownReport) load() (budget time.Duration, at time.Time, changed <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.changed == nil {
		r.changed = make(chan struct{})
	}
	return r.budget, r.at, r.changed
}

// grace is how long a stopped process is waited for before it is killed:
// the budget it reported, timed from the stop, or from the report when that
// came later; the fallback until it reports one. A report during the grace
// moves its end, earlier or later.
type grace struct {
	began    time.Time
	report   *teardownReport // nil: the fallback alone
	fallback func() time.Duration
}

// end is when the grace ends as things stand, and what is closed once that
// may change.
func (g *grace) end() (time.Time, <-chan struct{}) {
	if g.report == nil {
		return g.began.Add(g.fallback()), nil
	}
	budget, at, changed := g.report.load()
	if budget <= 0 {
		return g.began.Add(g.fallback()), changed
	}
	return later(g.began, at).Add(budget), changed
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// wait waits for done until the grace ends, and reports whether it ended
// first and the grace it came to. A report after it ended changes nothing.
func (g *grace) wait(done <-chan struct{}) (expired bool, given time.Duration) {
	for {
		end, changed := g.end()
		timer := time.NewTimer(time.Until(end))
		select {
		case <-done:
			timer.Stop()
			return false, end.Sub(g.began)
		case <-changed:
			timer.Stop()
		case <-timer.C:
			select {
			case <-done:
				return false, end.Sub(g.began)
			default:
				return true, end.Sub(g.began)
			}
		}
	}
}

// context is a context that ends with the grace; cancel releases it.
func (g *grace) context() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		if expired, _ := g.wait(ctx.Done()); expired {
			cancel()
		}
	}()
	return ctx, cancel
}
