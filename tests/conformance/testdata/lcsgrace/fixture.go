//go:build unix

// Package lcsgrace binds a shared fixture whose setup takes 1.5s, whatever
// its context, and whose AfterAll freezes its process, which then never
// exits on its own: a run stopped during the setup shows how long the
// runner waits for it.
package lcsgrace

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"syscall"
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

// FrozenSharedFixture declares a 10s Timeout: its share of the teardown
// budget, and its setup's bound.
type FrozenSharedFixture struct {
	State string
}

func (f *FrozenSharedFixture) SharedFixtureConfig() gotest.FixtureConfig {
	return gotest.FixtureConfig{Timeout: 10 * time.Second}
}

// BeforeAll comes up 1.5s after it began, a stop meanwhile or not.
func (f *FrozenSharedFixture) BeforeAll(ctx context.Context) error {
	mark("setting up")
	time.Sleep(1500 * time.Millisecond)
	f.State = "up"
	return nil
}

// AfterAll stops its own process, which only a kill ends then.
func (f *FrozenSharedFixture) AfterAll(ctx context.Context) error {
	mark("frozen")
	return syscall.Kill(os.Getpid(), syscall.SIGSTOP)
}
