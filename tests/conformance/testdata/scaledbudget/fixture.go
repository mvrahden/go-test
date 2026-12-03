// Package scaledbudget has one shared fixture whose Timeout is
// SCALEDBUDGET_TIMEOUT (1s unset). With SCALEDBUDGET_QUIET set, deriving its
// config takes that long, so its process reports no budget meanwhile; with
// SCALEDBUDGET_HANG set, its AfterAll never returns.
package scaledbudget

import (
	"context"
	"os"
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// HeldSharedFixture stays resident until the run ends.
type HeldSharedFixture struct {
	State string
}

func (f *HeldSharedFixture) SharedFixtureConfig() gotest.FixtureConfig {
	if quiet, err := time.ParseDuration(os.Getenv("SCALEDBUDGET_QUIET")); err == nil {
		time.Sleep(quiet)
	}
	timeout, err := time.ParseDuration(os.Getenv("SCALEDBUDGET_TIMEOUT"))
	if err != nil {
		timeout = time.Second
	}
	return gotest.FixtureConfig{Timeout: timeout}
}

func (f *HeldSharedFixture) BeforeAll(ctx context.Context) error {
	f.State = "up"
	return nil
}

func (f *HeldSharedFixture) AfterAll(ctx context.Context) error {
	if os.Getenv("SCALEDBUDGET_HANG") != "" {
		select {}
	}
	return nil
}
