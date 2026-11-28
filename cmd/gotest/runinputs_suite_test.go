package main_test

import (
	"context"
	"time"

	main "github.com/mvrahden/go-test/cmd/gotest"
	"github.com/mvrahden/go-test/internal/inputhash"
	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// RunInputsTestSuite: how long a run's stamp waits for its input hashes.
type RunInputsTestSuite struct{}

func (s *RunInputsTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second} // a stamp that never answers is given 5s
}

// asked is stamp's answer for m/a, and whether it came in time.
func asked(t *gotest.T, stamp func(pkg string) string) (hash string, timely bool) {
	answer := make(chan string, 1)
	gotest.Go(t, func() { answer <- stamp("m/a") })
	select {
	case hash = <-answer:
		return hash, true
	case <-time.After(testkit.Scaled(5 * time.Second)):
		return "", false
	}
}

func (s *RunInputsTestSuite) TestWaitingForTheHashes(t *gotest.T) {
	hashes := inputhash.Hashes{"m/a": "h-a"}

	t.It("gives a package its hash once the hashes are made", func(it *gotest.T) {
		ready := make(chan struct{})
		close(ready)
		stamp := main.ExportInputsStamp(it.Context(), ready, hashes)
		hash, timely := asked(it, stamp)
		gotest.True(it, timely)
		gotest.Equal(it, "h-a", hash)
	})
	t.It("gives none once the run's context has ended, the hashes still not made", func(it *gotest.T) {
		ready := make(chan struct{})
		ctx, cancel := context.WithCancel(it.Context())
		cancel()
		hash, timely := asked(it, main.ExportInputsStamp(ctx, ready, hashes))
		close(ready)
		gotest.True(it, timely, "the stamp still waits for the hashes after the run's context ended")
		gotest.Empty(it, hash)
	})
	t.It("gives the hash when the hashes are made and the context has ended", func(it *gotest.T) {
		ready := make(chan struct{})
		close(ready)
		ctx, cancel := context.WithCancel(it.Context())
		cancel()
		stamp := main.ExportInputsStamp(ctx, ready, hashes)
		for range 20 {
			gotest.Equal(it, "h-a", stamp("m/a"))
		}
	})
}
