package conventions_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// ShardPlanCommandTestSuite runs the command the platform jobs pick their
// packages with.
type ShardPlanCommandTestSuite struct {
	bin string // read-only after BeforeAll
}

func (s *ShardPlanCommandTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, SetupTimeout: 2 * time.Minute}
}

// BeforeAll builds the command once.
func (s *ShardPlanCommandTestSuite) BeforeAll(t *gotest.T) {
	bin := filepath.Join(t.TempDir(), "shardplan")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./internal/shardplan/cmd/shardplan")
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	gotest.NoError(t, err, "go build: %s", out)
	s.bin = bin
}

// AfterAll has nothing to release: the binary lives in a temp dir.
func (s *ShardPlanCommandTestSuite) AfterAll(t *gotest.T) {}

// An empty Timings names a file that does not exist.
func (s *ShardPlanCommandTestSuite) TestTheCommand(t *gotest.T) {
	for t, tc := range gotest.Each(t, []struct {
		Desc, Stdin, Shard, Timings, Stdout, Stderr string
		Exit                                        int
	}{
		{Desc: "the first of two shards", Stdin: "a\nb\nc\nd\n", Shard: "1/2", Timings: `{"a":10,"b":6,"c":5,"d":1}`, Stdout: "a d\n"},
		{Desc: "the second of two shards", Stdin: "a\nb\nc\nd\n", Shard: "2/2", Timings: `{"a":10,"b":6,"c":5,"d":1}`, Stdout: "b c\n"},
		{Desc: "a shard past the last", Stdin: "a\n", Shard: "3/2", Timings: `{}`, Stderr: "-shard", Exit: 2},
		{Desc: "a shard before the first", Stdin: "a\n", Shard: "0/2", Timings: `{}`, Stderr: "-shard", Exit: 2},
		{Desc: "a shard that is not i/n", Stdin: "a\n", Shard: "x", Timings: `{}`, Stderr: "-shard", Exit: 2},
		{Desc: "a timings file that is missing", Stdin: "a\n", Shard: "1/1", Exit: 2},
		{Desc: "a timings file that is not an object", Stdin: "a\n", Shard: "1/1", Timings: `[1]`, Stderr: "not a JSON object of numbers", Exit: 2},
		{Desc: "a timings file of strings", Stdin: "a\n", Shard: "1/1", Timings: `{"a":"x"}`, Stderr: "not a JSON object of numbers", Exit: 2},
		{Desc: "a timings file of null", Stdin: "a\n", Shard: "1/1", Timings: `null`, Stderr: "not a JSON object of numbers", Exit: 2},
		{Desc: "an empty shard", Stdin: "a\n", Shard: "2/3", Timings: `{}`, Stderr: "shard 2/3 is empty", Exit: 1},
	}) {
		timings := filepath.Join(t.TempDir(), "timings.json")
		if tc.Timings != "" {
			gotest.NoError(t, os.WriteFile(timings, []byte(tc.Timings), 0o600))
		}
		cmd := exec.CommandContext(t.Context(), s.bin, "-shard", tc.Shard, "-timings", timings) //nolint:gosec // G204: the binary BeforeAll built
		cmd.Stdin = strings.NewReader(tc.Stdin)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		_ = cmd.Run()
		gotest.Equal(t, tc.Exit, cmd.ProcessState.ExitCode(), "stderr: %s", stderr.String())
		gotest.Equal(t, tc.Stdout, stdout.String())
		gotest.Contains(t, stderr.String(), tc.Stderr)
	}
}
