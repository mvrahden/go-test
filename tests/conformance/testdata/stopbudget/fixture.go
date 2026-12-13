// Package stopbudget is a fixture-bound suite whose process lingers after
// its tests, or whose fixture setup hangs or freezes it: a stopped run of it
// shows how long the runner waits for it.
package stopbudget

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

var markMu sync.Mutex

// mark appends one line to the markers file the run under test reads back.
func mark(event string) {
	markMu.Lock()
	defer markMu.Unlock()
	f, err := os.OpenFile(filepath.Join(os.Getenv("GOTEST_CANARY_DIR"), "markers"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(event + "\n")
}

// BudgetFixture declares the Timeout STOPBUDGET_TIMEOUT names, 1s without
// it: the teardown budget the suite reports grows with it.
type BudgetFixture struct{}

func (f *BudgetFixture) FixtureConfig() gotest.FixtureConfig {
	d, err := time.ParseDuration(os.Getenv("STOPBUDGET_TIMEOUT"))
	if err != nil {
		d = time.Second
	}
	return gotest.FixtureConfig{Timeout: d}
}

// BeforeAll marks its start and then does what STOPBUDGET_SETUP names,
// whatever its context: freeze stops its own process, which only a kill ends
// then; a duration takes that long. A stop meanwhile comes during the setup.
func (f *BudgetFixture) BeforeAll(ctx context.Context) error {
	setup := os.Getenv("STOPBUDGET_SETUP")
	if setup == "" {
		return nil
	}
	mark("setting up")
	if setup == "freeze" {
		freeze()
	}
	if d, err := time.ParseDuration(setup); err == nil {
		time.Sleep(d)
	}
	return nil
}

func (f *BudgetFixture) AfterAll(ctx context.Context) error { return nil }
