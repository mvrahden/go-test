//go:build unix

package gotestrunner_test

import (
	"context"
	"fmt"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// SharedFixtureProtocolProcessTestSuite: a process that gets the protocol
// wrong after a good setup is still judged by how it exits.
type SharedFixtureProtocolProcessTestSuite struct{}

func (s *SharedFixtureProtocolProcessTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

// twiceDone reports its setup done twice, then exits 1 on the stop line.
const twiceDone = `printf '{"key":"_done","teardownBudget":"10s"}\n' >&3
sleep 0.2
printf '{"key":"_done","teardownBudget":"10s"}\n' >&3
while read -r line; do case $line in *'"verb":"stop"'*) exit 1;; esac; done`

func (s *SharedFixtureProtocolProcessTestSuite) TestASecondDoneKeepsTheTeardownVerdict(t *gotest.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	proc, err := gotestrunner.ExportLaunchSharedProcess(ctx, t.TempDir(), "sh", "-c", twiceDone)
	gotest.NoError(t, err, "starting the fake shared fixture process")
	waitErr := proc.WaitAllReady(ctx, 10*time.Second)
	time.Sleep(500 * time.Millisecond) // the second _done is read meanwhile
	setupErr := proc.SetupErr()
	teardownErr := proc.Teardown()

	t.When("the process reports _done twice after a good setup and fails its teardown", func(w *gotest.T) {
		w.It("the setup stays good", func(it *gotest.T) {
			gotest.NoError(it, waitErr)
			gotest.NoError(it, setupErr)
		})
		w.It("the teardown is judged by its exit status and names the protocol error", func(it *gotest.T) {
			gotest.ErrorContains(it, teardownErr, "teardown failed")
			gotest.ErrorContains(it, teardownErr, "_done twice")
		})
	})
}

// sameBudgetAck reports a 1s teardown budget, then answers the stop line
// 300ms later with an ack reporting the same budget, and keeps running.
const sameBudgetAck = `printf '{"key":"_done","teardownBudget":"1s"}\n' >&3
while read -r line; do case $line in *'"verb":"stop"'*) sleep 0.3; printf '{"key":"_cmd","id":99,"teardownBudget":"1s"}\n' >&3;; esac; done
while :; do sleep 0.05; done`

func (s *SharedFixtureProtocolProcessTestSuite) TestAnAckReportingTheSameBudgetExtendsNothing(t *gotest.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	proc, err := gotestrunner.ExportLaunchSharedProcess(ctx, t.TempDir(), "sh", "-c", sameBudgetAck)
	gotest.NoError(t, err, "starting the fake shared fixture process")
	waitErr := proc.WaitAllReady(ctx, 10*time.Second)
	teardownErr := proc.Teardown()

	t.When("an ack arriving while the teardown waits reports the budget it already has", func(w *gotest.T) {
		w.It("the process is force-killed at that budget, not that budget after the ack", func(it *gotest.T) {
			gotest.NoError(it, waitErr)
			gotest.ErrorContains(it, teardownErr, "force-killed after 1s;")
		})
	})
}

// boundedTeardown runs Teardown and returns how long it took and its error;
// one still waiting after bound is ended by killing the process, and says so.
func boundedTeardown(proc *gotestrunner.SharedFixtureProcess, bound time.Duration) (time.Duration, error) {
	began := time.Now()
	ended := make(chan error, 1)
	go func() { ended <- proc.Teardown() }()
	select {
	case err := <-ended:
		return time.Since(began), err
	case <-time.After(bound):
		_ = gotestrunner.ExportKillTree(proc)
		err := <-ended
		return time.Since(began), fmt.Errorf("teardown still waiting after %s, then: %v", bound, err)
	}
}

// doneAfterStop reports nothing until the stop line, then, 300ms later, its
// setup done with a 500ms teardown budget, and keeps running.
const doneAfterStop = `while read -r line; do case $line in *'"verb":"stop"'*) sleep 0.3; printf '{"key":"_done","teardownBudget":"500ms"}\n' >&3;; esac; done
while :; do sleep 0.05; done`

// shorterAck reports a 10s teardown budget, then answers the stop line 300ms
// later with an ack reporting 500ms, and keeps running.
const shorterAck = `printf '{"key":"_done","teardownBudget":"10s"}\n' >&3
while read -r line; do case $line in *'"verb":"stop"'*) sleep 0.3; printf '{"key":"_cmd","id":99,"teardownBudget":"500ms"}\n' >&3;; esac; done
while :; do sleep 0.05; done`

func (s *SharedFixtureProtocolProcessTestSuite) TestABudgetReportedDuringTheTeardown(t *gotest.T) {
	type row struct {
		Desc   string
		Script string
	}
	rows := []row{
		{Desc: "a first budget after the stop ends the 2m fallback", Script: doneAfterStop},
		{Desc: "a shorter budget after the stop ends the longer one", Script: shorterAck},
	}
	for t, r := range gotest.Each(t, rows) {
		ctx, cancel := context.WithCancel(t.Context())
		proc, err := gotestrunner.ExportLaunchSharedProcess(ctx, t.TempDir(), "sh", "-c", r.Script)
		gotest.NoError(t, err, "starting the fake shared fixture process")
		time.Sleep(200 * time.Millisecond) // a _done before the stop is read by then
		took, teardownErr := boundedTeardown(proc, testkit.Scaled(5*time.Second))
		cancel()
		gotest.ErrorContains(t, teardownErr, "force-killed after")
		gotest.GreaterOrEqual(t, took, 800*time.Millisecond)
		gotest.Less(t, took, testkit.Scaled(4*time.Second))
	}
}

// failedBeside reports a failed setup, then on the stop line a sibling
// teardown that failed, and exits 1.
const failedBeside = `printf '{"key":"_done","error":"one or more shared fixtures failed","teardownBudget":"10s"}\n' >&3
while read -r line; do case $line in *'"verb":"stop"'*) printf '{"key":"_teardown","error":"StuckSharedFixture: teardown failed"}\n' >&3; exit 1;; esac; done`

// failedAlone reports a failed setup and exits 1 on the stop line, its
// teardowns all passed.
const failedAlone = `printf '{"key":"_done","error":"one or more shared fixtures failed","teardownBudget":"10s"}\n' >&3
while read -r line; do case $line in *'"verb":"stop"'*) echo "StuckSharedFixture.AfterAll failed: only words" >&2; exit 1;; esac; done`

func (s *SharedFixtureProtocolProcessTestSuite) TestATeardownReportedBesideAFailedSetup(t *gotest.T) {
	type row struct {
		Desc     string
		Script   string
		Teardown string
	}
	rows := []row{
		{Desc: "a _teardown line names a failed teardown", Script: failedBeside, Teardown: "shared fixture teardown failed: StuckSharedFixture: teardown failed"},
		{Desc: "stderr alone reads like a failed teardown", Script: failedAlone},
	}
	for t, r := range gotest.Each(t, rows) {
		ctx, cancel := context.WithCancel(t.Context())
		proc, err := gotestrunner.ExportLaunchSharedProcess(ctx, t.TempDir(), "sh", "-c", r.Script)
		gotest.NoError(t, err, "starting the fake shared fixture process")
		gotest.Error(t, proc.WaitAllReady(ctx, 10*time.Second))
		teardownErr := proc.Teardown()
		cancel()
		if r.Teardown == "" {
			gotest.NoError(t, teardownErr)
			continue
		}
		gotest.Error(t, teardownErr)
		gotest.Equal(t, r.Teardown, teardownErr.Error())
	}
}
