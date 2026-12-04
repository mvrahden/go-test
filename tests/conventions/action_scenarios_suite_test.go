package conventions_test

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// ActionScenariosTestSuite runs the action's test and scenarios steps under
// a stand-in CLI: asked for scenarios, the run keeps its stream, and the
// report judged by it lands in the step summary.
type ActionScenariosTestSuite struct{}

func (s *ActionScenariosTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second}
}

func (s *ActionScenariosTestSuite) SuiteGuard() string {
	return unixActionGuard()
}

// scenariosCLI logs each call, knows --events-file and, unless
// STANDIN_NO_SCENARIOS, scenarios --input, writes the files --events-file
// and --output name, and from scenarios prints STANDIN_STDERR to stderr and
// exits STANDIN_SCENARIOS_EXIT. Its help runs on past a pipe's buffer, as
// auditCLI's does.
const scenariosCLI = `#!/usr/bin/env bash
echo "$*" >> "$STANDIN_LOG"
out=""
for a in "$@"; do
  case "$a" in
    --help)
      echo "  --events-file=<file>"
      [ "$1" = scenarios ] && [ -z "$STANDIN_NO_SCENARIOS" ] && echo "  --input=<file>"
      printf '%1048576s\n' ''; exit 0 ;;
    --events-file=*) echo '{}' > "${a#--events-file=}" ;;
    --output=*) out="${a#--output=}" ;;
  esac
done
if [ "$1" = scenarios ]; then
  [ -n "$STANDIN_STDERR" ] && printf '%s\n' "$STANDIN_STDERR" >&2
  code="${STANDIN_SCENARIOS_EXIT:-0}"
  [ "$code" != 2 ] && [ -n "$out" ] && echo "## Scenarios from the stand-in" > "$out"
  exit "$code"
fi
exit 0
`

// runStep runs the action's step key in a fresh directory with the inputs
// and the stand-in as GOTEST_BIN, plus env.
func (s *ActionScenariosTestSuite) runStep(t *gotest.T, key string, inputs map[string]string, env ...string) auditRun {
	action := readAction(t)
	st := actionStepNamed(t, action, key)
	tools := t.TempDir()
	cli, log := filepath.Join(tools, "gotest"), filepath.Join(tools, "calls")
	gotest.NoError(t, os.WriteFile(cli, []byte(scenariosCLI), 0o700)) //nolint:gosec // G306: an executable
	vars := append(inputEnv(t, action, &st, inputs), "GOTEST_BIN="+cli, "STANDIN_LOG="+log, "GO_LOG="+filepath.Join(tools, "go.log"))
	run := runActionStep(t, st.Run, t.TempDir(), map[string]string{"go": coverGo}, append(vars, env...)...)
	data, _ := os.ReadFile(log)
	var calls []string
	if text := strings.TrimSpace(string(data)); text != "" {
		calls = strings.Split(text, "\n")
	}
	return auditRun{actionRun: run, calls: calls}
}

// stream is a saved stream for the scenarios step to read.
func (s *ActionScenariosTestSuite) stream(t *gotest.T) string {
	stream := filepath.Join(t.TempDir(), "events.json")
	gotest.NoError(t, os.WriteFile(stream, []byte("{}\n"), 0o600))
	return stream
}

func (s *ActionScenariosTestSuite) TestAnUnknownScenariosValueFailsBeforeRunning(t *gotest.T) {
	run := s.runStep(t, "test", map[string]string{"scenarios": "yes"})
	gotest.Equal(t, 2, run.exit)
	gotest.Contains(t, run.stdout, "::error::scenarios must be true or false; got yes")
	gotest.Empty(t, run.calls)
}

func (s *ActionScenariosTestSuite) TestAScenariosRunKeepsItsStream(t *gotest.T) {
	run := s.runStep(t, "test", map[string]string{"scenarios": "true"}, "EVENT_NAME=push")
	gotest.Equal(t, 0, run.exit, "stdout: %s", run.stdout)
	stream := filepath.Join(run.temp, "gotest-run-events.json")
	gotest.Contains(t, run.call("summary --github"), " --events-file="+stream+" ")
	gotest.Contains(t, run.output, "stream="+stream+"\n")
	gotest.NotContains(t, run.output, "events-file=", "the events-file output stays the caller's")
}

func (s *ActionScenariosTestSuite) TestTheScenariosAreOffUnlessAsked(t *gotest.T) {
	action := readAction(t)
	gotest.Equal(t, "false", action.Inputs["scenarios"].Default)
	gotest.Empty(t, action.Inputs["scenarios-fail-on"].Default)
	gotest.Contains(t, actionStepNamed(t, action, "scenarios").If, "inputs.scenarios == 'true'")
	run := s.runStep(t, "test", nil, "EVENT_NAME=pull_request")
	gotest.Equal(t, 0, run.exit, "stdout: %s", run.stdout)
	gotest.Len(t, run.calls, 1, "no --help probe: calls %v", run.calls)
	gotest.NotContains(t, run.output, "stream=")
}

func (s *ActionScenariosTestSuite) TestTheReportLandsInTheStepSummary(t *gotest.T) {
	stream := s.stream(t)
	run := s.runStep(t, "scenarios", map[string]string{"packages": "./a/...\n./b"}, "STREAM="+stream)
	gotest.Equal(t, 0, run.exit, "stdout: %s", run.stdout)
	report := filepath.Join(run.temp, "gotest-scenarios.md")
	gotest.Equal(t, "scenarios --input="+stream+" --format=md --output="+report+" ./a/... ./b", run.call("scenarios --input"))
	gotest.Contains(t, run.summary, "## Scenarios from the stand-in\n")
	gotest.Contains(t, run.output, "scenarios-report="+report+"\n")
}

func (s *ActionScenariosTestSuite) TestWhenTheReportIsSkipped(t *gotest.T) {
	t.When("the gotest in use has no scenarios command", func(w *gotest.T) {
		run := s.runStep(w, "scenarios", nil, "STREAM="+s.stream(w), "STANDIN_NO_SCENARIOS=1")
		w.It("notes it in the summary and runs nothing", func(it *gotest.T) {
			gotest.Equal(it, 0, run.exit, "stdout: %s", run.stdout)
			gotest.Empty(it, run.call("scenarios --input"))
			gotest.Contains(it, run.summary, "> gotest scenarios skipped: the gotest in use has no scenarios command\n")
			gotest.NotContains(it, run.output, "scenarios-report=")
		})
	})
	t.When("the run saved no stream", func(w *gotest.T) {
		run := s.runStep(w, "scenarios", nil)
		w.It("notes it in the summary and runs nothing", func(it *gotest.T) {
			gotest.Equal(it, 0, run.exit, "stdout: %s", run.stdout)
			gotest.Empty(it, run.call("scenarios --input"))
			gotest.Contains(it, run.summary, "> gotest scenarios skipped: the run saved no event stream\n")
		})
	})
	t.When("the module has no spec file", func(w *gotest.T) {
		run := s.runStep(w, "scenarios", map[string]string{"scenarios-fail-on": "unbound"}, "STREAM="+s.stream(w),
			"STANDIN_SCENARIOS_EXIT=2", "STANDIN_STDERR=FAIL: reading the spec files: no spec.md under specs, openspec/specs")
		w.It("notes the CLI's sentence in the summary, even under a policy", func(it *gotest.T) {
			gotest.Equal(it, 0, run.exit, "stdout: %s", run.stdout)
			gotest.Contains(it, run.summary, "> gotest scenarios skipped: reading the spec files: no spec.md under specs, openspec/specs\n")
			gotest.NotContains(it, run.output, "scenarios-report=")
		})
	})
}

func (s *ActionScenariosTestSuite) TestOnlyAPolicyTheCallerSetFailsTheStep(t *gotest.T) {
	for t, tc := range gotest.Each(t, []struct {
		Desc, failOn, code string
		exit               int
		args, stdout       string
	}{
		{Desc: "a held policy", failOn: "unbound", code: "0", exit: 0, args: " --fail-on=unbound"},
		{Desc: "the CLI's own policy breached", code: "1", exit: 0, stdout: "::warning title=gotest scenarios::a scenario is failing or ambiguous; the report says which"},
		{Desc: "the caller's policy breached", failOn: "unbound,failing", code: "1", exit: 1, args: " --fail-on=unbound,failing"},
		{Desc: "an error without a policy", code: "2", exit: 0, stdout: "::warning title=gotest scenarios::gotest scenarios exited 2: scenmod/a does not compile"},
		{Desc: "an error under a policy", failOn: "unbound", code: "2", exit: 2, args: " --fail-on=unbound"},
	}) {
		stream := s.stream(t)
		run := s.runStep(t, "scenarios", map[string]string{"scenarios-fail-on": tc.failOn}, "STREAM="+stream,
			"STANDIN_SCENARIOS_EXIT="+tc.code, "STANDIN_STDERR=FAIL: scenmod/a does not compile")
		gotest.Equal(t, tc.exit, run.exit, "stdout: %s", run.stdout)
		report := filepath.Join(run.temp, "gotest-scenarios.md")
		gotest.Equal(t, "scenarios --input="+stream+" --format=md --output="+report+tc.args+" ./...", run.call("scenarios --input"))
		if tc.stdout != "" {
			gotest.Contains(t, run.stdout, tc.stdout)
		}
		if tc.code == "1" {
			gotest.Contains(t, run.summary, "## Scenarios from the stand-in\n", "the report is posted before the step fails")
		}
	}
}
