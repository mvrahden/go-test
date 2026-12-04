package skills_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// PluginHooksPowerShellTestSuite: the PowerShell wrapper, which Codex runs
// on Windows, hands each event to gotest hook as the sh wrapper does. It
// runs Windows PowerShell where there is one, else pwsh.
//
//nolint:lifecycle-pair // BeforeAll builds the stub into a temp dir the test removes
type PluginHooksPowerShellTestSuite struct {
	shell, stub string
}

func (s *PluginHooksPowerShellTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 90 * time.Second}
}

// powerShell is the PowerShell the wrapper runs under here; "" for none.
func powerShell() string {
	names := []string{"pwsh"}
	if runtime.GOOS == "windows" {
		names = []string{"powershell", "pwsh"}
	}
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func (s *PluginHooksPowerShellTestSuite) SuiteGuard() string {
	if powerShell() == "" {
		return "no PowerShell on PATH"
	}
	return ""
}

func (s *PluginHooksPowerShellTestSuite) BeforeAll(t *gotest.T) {
	s.shell = powerShell()
	s.stub = filepath.Join(t.TempDir(), "stubgotest"+exeSuffix())
	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", s.stub, "./testdata/stubgotest").CombinedOutput() //nolint:gosec // G204: the test's own stub, built to a temp path
	gotest.NoError(t, err, "%s", out)
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// psCall is one run of the PowerShell wrapper: in dir (a fresh one when
// empty), with the stub on PATH as each of stubs, and git when withGit.
type psCall struct {
	dir     string
	stubs   []string
	withGit bool
	env     []string
}

// psRun is what one run of the wrapper left behind, with the stub's log.
type psRun struct {
	stdout, stderr, calls string
	err                   error
}

func (s *PluginHooksPowerShellTestSuite) run(t *gotest.T, c psCall, event, input string) psRun {
	if c.dir == "" {
		c.dir = t.TempDir()
	}
	bin := t.TempDir()
	data, err := os.ReadFile(s.stub)
	gotest.NoError(t, err)
	for _, name := range c.stubs {
		gotest.NoError(t, os.WriteFile(filepath.Join(bin, name+exeSuffix()), data, 0o700)) //nolint:gosec // G306: a stub the wrapper runs
	}
	path := bin
	if c.withGit {
		git, err := exec.LookPath("git")
		gotest.NoError(t, err)
		path += string(os.PathListSeparator) + filepath.Dir(git)
	}
	calls := filepath.Join(t.TempDir(), "calls")
	script, err := filepath.Abs(filepath.Join("hooks", "gotest-hook.ps1"))
	gotest.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), s.shell, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, event) //nolint:gosec // G204: the plugin's own wrapper
	cmd.Dir = c.dir
	// No checkout above dir counts, and no user's git configuration.
	cmd.Env = append(wrapperBaseEnv(), "PATH="+path, "STUB_LOG="+calls,
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(c.dir), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	cmd.Env = append(cmd.Env, c.env...)
	cmd.Stdin = bytes.NewBufferString(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	logged, _ := os.ReadFile(calls) //nolint:gosec // G304: the stub's own log
	return psRun{stdout: stdout.String(), stderr: stderr.String(), calls: string(logged), err: err}
}

// wrapperBaseEnv is this process's environment without what the wrapper
// reads: PATH, the project dir, GOPROXY and the stub's variables.
func wrapperBaseEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(name) {
		case "PATH", "CLAUDE_PROJECT_DIR", "GOPROXY", "STUB_LOG", "STUB_HELP", "STUB_ANSWER":
			continue
		}
		env = append(env, kv)
	}
	return env
}

// toolModule is a fresh module whose go.mod declares the gotest tool.
func toolModule(t *gotest.T, tool bool) string {
	dir := t.TempDir()
	mod := "module example.com/m\n\ngo 1.26\n"
	if tool {
		mod += "\ntool github.com/mvrahden/go-test/cmd/gotest\n"
	}
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600))
	return dir
}

func (s *PluginHooksPowerShellTestSuite) TestTheWrapperFindsGotest(t *gotest.T) {
	t.When("neither go nor gotest is on PATH", func(w *gotest.T) {
		run := s.run(w, psCall{}, "pre-shell", preShellEvent)
		w.It("exits 0 and writes nothing", func(it *gotest.T) {
			gotest.NoError(it, run.err, "stderr: %s", run.stderr)
			gotest.Empty(it, run.stdout)
			gotest.Empty(it, run.stderr)
		})
	})
	t.When("the gotest on PATH does not know the hook command", func(w *gotest.T) {
		run := s.run(w, psCall{stubs: []string{"gotest"}, env: []string{"STUB_HELP=old"}}, "pre-shell", preShellEvent)
		w.It("asks only for its help, exits 0 and writes nothing", func(it *gotest.T) {
			gotest.NoError(it, run.err, "stderr: %s", run.stderr)
			gotest.Empty(it, run.stdout)
			gotest.Empty(it, run.stderr)
			gotest.Equal(it, "gotest help hook\n", run.calls)
		})
	})
	t.When("the gotest on PATH knows the hook command", func(w *gotest.T) {
		run := s.run(w, psCall{stubs: []string{"gotest"}}, "pre-shell", preShellEvent)
		w.It("hands it the event and its input, and passes its answer on", func(it *gotest.T) {
			gotest.NoError(it, run.err, "stderr: %s", run.stderr)
			gotest.Equal(it, "answer to hook pre-shell: "+preShellEvent+"\n", run.stdout)
			gotest.Empty(it, run.stderr)
		})
	})
	t.When("the module declares the tool and go is on PATH", func(w *gotest.T) {
		run := s.run(w, psCall{dir: toolModule(w, true), stubs: []string{"go", "gotest"}}, "post-edit", `{"tool_input":{"file_path":"a_test.go"}}`)
		w.It("runs the module's go tool gotest, not the gotest on PATH", func(it *gotest.T) {
			gotest.NoError(it, run.err, "stderr: %s", run.stderr)
			gotest.Equal(it, "go help hook\ngo hook post-edit\n", run.calls)
			gotest.Equal(it, `answer to hook post-edit: {"tool_input":{"file_path":"a_test.go"}}`+"\n", run.stdout)
		})
	})
	t.When("the event is none of gotest's business", func(w *gotest.T) {
		w.It("starts no gotest", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc, event, input string
			}{
				{Desc: "a shell command that is not go test", event: "pre-shell", input: `{"tool_input":{"command":"ls -la"}}`},
				{Desc: "an edit of a file that is not a test", event: "post-edit", input: `{"tool_input":{"file_path":"a.go"}}`},
			}) {
				run := s.run(sub, psCall{stubs: []string{"gotest"}}, row.event, row.input)
				gotest.NoError(sub, run.err, "stderr: %s", run.stderr)
				gotest.Empty(sub, run.stdout)
				gotest.Empty(sub, run.calls)
			}
		})
	})
}

func (s *PluginHooksPowerShellTestSuite) TestTheEndOfATurn(t *gotest.T) {
	const stopEvent = `{"hook_event_name":"Stop"}`
	t.When("the turn ends in a checkout with a changed Go file", func(w *gotest.T) {
		dir := checkout(w)
		gotest.NoError(w, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nvar x = 1\n"), 0o600))
		run := s.run(w, psCall{dir: dir, stubs: []string{"gotest"}, withGit: true}, "stop", stopEvent)
		w.It("hands gotest the stop event", func(it *gotest.T) {
			gotest.NoError(it, run.err, "stderr: %s", run.stderr)
			gotest.Equal(it, "gotest help hook\ngotest hook stop\n", run.calls)
		})
	})
	t.When("the turn ends outside a checkout, without git, or with no Go file changed", func(w *gotest.T) {
		w.It("starts no gotest", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc    string
				dir     func(*gotest.T) string
				withGit bool
			}{
				{Desc: "outside a checkout", dir: func(t *gotest.T) string { return t.TempDir() }, withGit: true},
				{Desc: "without git", dir: func(t *gotest.T) string {
					dir := checkout(t)
					gotest.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nvar x = 1\n"), 0o600))
					return dir
				}},
				{Desc: "only a file that is not Go changed", dir: func(t *gotest.T) string {
					dir := checkout(t)
					gotest.NoError(t, os.WriteFile(filepath.Join(dir, "README"), []byte("b\n"), 0o600))
					return dir
				}, withGit: true},
			}) {
				run := s.run(sub, psCall{dir: row.dir(sub), stubs: []string{"gotest"}, withGit: row.withGit}, "stop", stopEvent)
				gotest.NoError(sub, run.err, "stderr: %s", run.stderr)
				gotest.Empty(sub, run.stdout)
				gotest.Empty(sub, run.calls)
			}
		})
	})
}

// hookContext is the additional context of a hook answer on stdout.
func hookContext(t *gotest.T, stdout string) string {
	var answer struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	gotest.NoError(t, json.Unmarshal([]byte(stdout), &answer), "stdout: %s", stdout)
	gotest.Equal(t, "PreToolUse", answer.HookSpecificOutput.HookEventName)
	return answer.HookSpecificOutput.AdditionalContext
}

// bareGotestNote is the note on a bare gotest, as the wrappers write it.
const bareGotestNote = "This runs the gotest first on PATH, whatever version it is, not the one this module pins in go.mod with its tool line: run `go tool gotest` with the same arguments instead."

func (s *PluginHooksPowerShellTestSuite) TestABareGotest(t *gotest.T) {
	t.When("a shell command runs a bare gotest in a module that declares the tool", func(w *gotest.T) {
		w.It("answers with the note in the shape gotest hook answers in", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc, command string
			}{
				{Desc: "alone", command: "gotest ./..."},
				{Desc: "after a cd and an assignment", command: `cd a && FOO=1 gotest -v`},
				{Desc: "on a line of its own", command: `ls\ngotest`},
			}) {
				run := s.run(sub, psCall{dir: toolModule(sub, true)}, "pre-shell", `{"tool_input":{"command":"`+row.command+`"}}`)
				gotest.NoError(sub, run.err, "stderr: %s", run.stderr)
				gotest.Equal(sub, bareGotestNote, hookContext(sub, run.stdout))
			}
		})
		w.It("joins the note to gotest hook's own note", func(it *gotest.T) {
			run := s.run(it, psCall{dir: toolModule(it, true), stubs: []string{"gotest"}, env: []string{`STUB_ANSWER={"hookSpecificOutput":{"hookEventName":"PreToolUse","additionalContext":"the CLI's note"}}`}},
				"pre-shell", `{"tool_input":{"command":"gotest ./... && go test ./..."}}`)
			gotest.NoError(it, run.err, "stderr: %s", run.stderr)
			gotest.Equal(it, bareGotestNote+"\n\nthe CLI's note", hookContext(it, run.stdout))
		})
	})
	t.When("a shell command runs gotest otherwise, or outside a module that declares the tool", func(w *gotest.T) {
		w.It("adds no note", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc, command string
				tool          bool
			}{
				{Desc: "go tool gotest", command: "go tool gotest ./...", tool: true},
				{Desc: "a gotest by its path", command: "./gotest ./...", tool: true},
				{Desc: "a word that only holds gotest", command: "echo gotest", tool: true},
				{Desc: "a module without the tool line", command: "gotest ./..."},
			}) {
				run := s.run(sub, psCall{dir: toolModule(sub, row.tool)}, "pre-shell", `{"tool_input":{"command":"`+row.command+`"}}`)
				gotest.NoError(sub, run.err, "stderr: %s", run.stderr)
				gotest.Empty(sub, run.stdout)
			}
		})
	})
}
