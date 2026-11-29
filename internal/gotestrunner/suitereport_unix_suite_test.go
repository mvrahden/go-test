//go:build unix

package gotestrunner_test

import (
	"time"

	"github.com/mvrahden/go-test/internal/control"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// SuiteSaidTestSuite holds what a suite's result keeps of what its process
// said on the channel. A shell stands in for the process: descriptor 3 is
// its channel.
type SuiteSaidTestSuite struct{}

func (s *SuiteSaidTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second}
}

func (s *SuiteSaidTestSuite) TestWhatASuiteProcessSaid(t *gotest.T) {
	entries := []struct {
		Desc   string
		script string
		hello  int
		ended  int
	}{
		{Desc: "hello 2 and a done line", script: `echo "hello 2 $$" >&3; echo "done 00000000000000aa ok" >&3; exit 0`, hello: 2, ended: 1},
		{Desc: "hello 1 and nothing", script: `echo "hello 1 $$" >&3; exit 0`, hello: 1},
		{Desc: "no hello", script: `exec 3<&-; exit 0`},
		{Desc: "200 done lines written as the process ends", script: `echo "hello 2 $$" >&3; i=0; while [ $i -lt 200 ]; do echo "done 00000000000000aa failed" >&3; i=$((i+1)); done; exit 0`, hello: 2, ended: 200},
	}
	var first gotestrunner.SuiteResult
	for sub, row := range gotest.Each(t, entries) {
		target := gotestrunner.SuiteTarget{
			SuiteSpec:  gotestrunner.SuiteSpec{Package: "example.com/pkg", SuiteName: "TestFooSuite"},
			Exec:       []string{"/bin/sh", "-c", row.script, sub.TempDir()},
			BinaryPath: "suite.test",
		}
		res := gotestrunner.RunSingleSuite(sub.Context(), target, nil, false)
		if row.ended == 1 {
			first = res
		}
		gotest.Equal(sub, 0, res.ExitCode, "stderr: %s", res.Stderr)
		gotest.Equal(sub, row.hello, res.Hello)
		gotest.Len(sub, res.Ended, row.ended)
	}
	gotest.Equal(t, []control.Line{{Kind: control.Done, Func: 0xaa, Ended: control.EndedOK}}, first.Ended)
}
