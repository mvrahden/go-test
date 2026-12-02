// Package fixatail has an exclusive suite whose shared fixture starts at the
// barrier after the bulk suites and hangs there. It declares a two-second
// Timeout and hangs for 20s, ignoring its context, or declares none with
// FIXA_UNBOUNDED=1 and hangs until its context ends.
package fixatail

import (
	"context"
	"fmt"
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

// HangSharedFixture never comes up.
type HangSharedFixture struct {
	State string
}

func (f *HangSharedFixture) SharedFixtureConfig() gotest.FixtureConfig {
	if os.Getenv("FIXA_UNBOUNDED") == "1" {
		return gotest.FixtureConfig{Timeout: gotest.NoDeadline}
	}
	return gotest.FixtureConfig{Timeout: 2 * time.Second}
}

func (f *HangSharedFixture) BeforeAll(ctx context.Context) error {
	mark("hang.BeforeAll")
	mark(fmt.Sprintf("pid=%d", os.Getpid()))
	if os.Getenv("FIXA_UNBOUNDED") == "1" {
		<-ctx.Done()
		mark("hang.BeforeAll context ended")
		return ctx.Err()
	} else {
		hangPastTheBudget()
	}
	f.State = "up"
	return nil
}

func (f *HangSharedFixture) AfterAll(ctx context.Context) error { return nil }

// hangPastTheBudget ignores the setup's context for 20s, well past its 2s
// budget: nothing but the force-kill ends a BeforeAll that ignores its
// context, so it returns by itself, once the run has given up on it, and its
// teardown is not left to the force-kill.
func hangPastTheBudget() {
	time.Sleep(20 * time.Second)
}
