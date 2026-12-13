//go:build unix

package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// pluginWrappers runs the plugin's hook wrappers with a stub for gotest
// and for go running it as a tool, in a PATH of their own.
type pluginWrappers struct {
	root, stub string
}

func newPluginWrappers(t *gotest.T) pluginWrappers {
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	stub := filepath.Join(t.TempDir(), "stubgotest")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", stub, "./skills/testdata/stubgotest")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	gotest.NoError(t, err, "%s", out)
	return pluginWrappers{root: root, stub: stub}
}

// wrapperCall is one run of a wrapper: in dir, with the stub on PATH as
// each of stubs, git when withGit, and env added.
type wrapperCall struct {
	dir     string
	stubs   []string
	withGit bool
	env     []string
}

// wrapperResult is what a wrapper wrote and the stub's log of its calls.
type wrapperResult struct {
	stdout, calls string
}

// run runs the sh wrapper, or the PowerShell one under shell when given.
func (p pluginWrappers) run(t *gotest.T, shell string, c wrapperCall, event, input string) wrapperResult {
	bin := t.TempDir()
	tools := []string{"cat", "grep", "dirname"}
	if c.withGit {
		tools = append(tools, "git")
	}
	for _, tool := range tools {
		path, err := exec.LookPath(tool)
		gotest.NoError(t, err)
		gotest.NoError(t, os.Symlink(path, filepath.Join(bin, tool)))
	}
	for _, name := range c.stubs {
		gotest.NoError(t, os.Symlink(p.stub, filepath.Join(bin, name)))
	}
	calls := filepath.Join(t.TempDir(), "calls")
	var cmd *exec.Cmd
	if shell == "" {
		sh, err := exec.LookPath("sh")
		gotest.NoError(t, err)
		cmd = exec.CommandContext(t.Context(), sh, filepath.Join(p.root, "skills", "hooks", "gotest-hook.sh"), event) //nolint:gosec // G204: the plugin's own wrapper
	} else {
		cmd = exec.CommandContext(t.Context(), shell, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(p.root, "skills", "hooks", "gotest-hook.ps1"), event) //nolint:gosec // G204: the plugin's own wrapper
	}
	cmd.Dir = c.dir
	// No checkout above dir counts, and no user's git configuration.
	cmd.Env = append([]string{"PATH=" + bin, "HOME=" + c.dir, "STUB_LOG=" + calls, "GIT_CEILING_DIRECTORIES=" + filepath.Dir(c.dir), "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1"}, c.env...)
	cmd.Stdin = bytes.NewBufferString(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	gotest.NoError(t, cmd.Run(), "stderr: %s", stderr.String())
	logged, _ := os.ReadFile(calls) //nolint:gosec // G304: the stub's own log
	return wrapperResult{stdout: stdout.String(), calls: string(logged)}
}

// pinnedModule is a fresh module, its go.mod declaring the gotest tool when
// tool is set.
func pinnedModule(t *gotest.T, tool bool) string {
	dir := t.TempDir()
	mod := "module example.com/m\n\ngo 1.26\n"
	if tool {
		mod += "\ntool github.com/mvrahden/go-test/cmd/gotest\n"
	}
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600))
	return dir
}

// shellEvent is a PreToolUse event for command, & as an agent writes it.
func shellEvent(command string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{"hook_event_name": "PreToolUse", "tool_input": map[string]string{"command": command}})
	return strings.TrimSuffix(b.String(), "\n")
}

// CLIPluginHookNoteTestSuite: the plugin's wrapper notes a bare gotest in
// a module that pins the tool.
//
//nolint:lifecycle-pair // BeforeAll builds the stub into a temp dir the test removes
type CLIPluginHookNoteTestSuite struct {
	wrappers pluginWrappers
}

func (s *CLIPluginHookNoteTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 45 * time.Second}
}

func (s *CLIPluginHookNoteTestSuite) SuiteGuard() string {
	if _, err := exec.LookPath("sh"); err != nil {
		return "sh not found"
	}
	return ""
}

func (s *CLIPluginHookNoteTestSuite) BeforeAll(t *gotest.T) {
	s.wrappers = newPluginWrappers(t)
}

func (s *CLIPluginHookNoteTestSuite) TestABareGotest(t *gotest.T) {
	t.When("an agent is about to run a bare gotest in a module whose go.mod declares the gotest tool", func(w *gotest.T) {
		w.It("the wrapper exits 0 with a note that the gotest on PATH runs, not the version go.mod pins, and to run go tool gotest instead, and no permission decision", func(it *gotest.T) {
			run := s.wrappers.run(it, "", wrapperCall{dir: pinnedModule(it, true)}, "pre-shell", shellEvent("cd . && gotest ./..."))
			var answer struct {
				HookSpecificOutput map[string]string `json:"hookSpecificOutput"`
			}
			gotest.NoError(it, json.Unmarshal([]byte(run.stdout), &answer), "stdout: %s", run.stdout)
			gotest.Equal(it, "PreToolUse", answer.HookSpecificOutput["hookEventName"])
			gotest.Regexp(it, "^This runs the gotest first on PATH, .*not the one this module pins in go.mod.*: run `go tool gotest` with the same arguments instead.$", answer.HookSpecificOutput["additionalContext"])
			gotest.NotContains(it, answer.HookSpecificOutput, "permissionDecision")
		})
		w.It("joins the note before the note of gotest hook pre-shell when that gives one", func(it *gotest.T) {
			cli := `{"hookSpecificOutput":{"hookEventName":"PreToolUse","additionalContext":"the CLI's note"}}`
			run := s.wrappers.run(it, "", wrapperCall{dir: pinnedModule(it, true), stubs: []string{"gotest"}, env: []string{"STUB_ANSWER=" + cli}}, "pre-shell", shellEvent("gotest ./... && go test ./..."))
			var answer struct {
				HookSpecificOutput map[string]string `json:"hookSpecificOutput"`
			}
			gotest.NoError(it, json.Unmarshal([]byte(run.stdout), &answer), "stdout: %s", run.stdout)
			gotest.Regexp(it, "^This runs the gotest first on PATH, .*instead.\n\nthe CLI's note$", answer.HookSpecificOutput["additionalContext"])
		})
	})

	t.When("an agent is about to run go tool gotest, a gotest by its path, or a bare gotest in a module whose go.mod does not declare the tool", func(w *gotest.T) {
		w.It("the wrapper exits 0 and writes nothing", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc, command string
				tool          bool
			}{
				{Desc: "go tool gotest", command: "go tool gotest ./...", tool: true},
				{Desc: "a gotest by its path", command: "./bin/gotest ./...", tool: true},
				{Desc: "a module without the tool line", command: "gotest ./..."},
			}) {
				run := s.wrappers.run(sub, "", wrapperCall{dir: pinnedModule(sub, row.tool)}, "pre-shell", shellEvent(row.command))
				gotest.Empty(sub, run.stdout)
			}
		})
	})
}

// CLIPluginHookPowerShellTestSuite: the PowerShell wrapper answers as the
// sh wrapper does.
//
//nolint:lifecycle-pair // BeforeAll builds the stub into a temp dir the test removes
type CLIPluginHookPowerShellTestSuite struct {
	wrappers pluginWrappers
	pwsh     string
}

func (s *CLIPluginHookPowerShellTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 90 * time.Second}
}

func (s *CLIPluginHookPowerShellTestSuite) SuiteGuard() string {
	if _, err := exec.LookPath("sh"); err != nil {
		return "sh not found"
	}
	if _, err := exec.LookPath("pwsh"); err != nil {
		return "pwsh not found"
	}
	return ""
}

func (s *CLIPluginHookPowerShellTestSuite) BeforeAll(t *gotest.T) {
	s.wrappers = newPluginWrappers(t)
	pwsh, err := exec.LookPath("pwsh")
	gotest.NoError(t, err)
	s.pwsh = pwsh
}

// changedCheckout is a git checkout with a committed Go file changed since.
func changedCheckout(t *gotest.T) string {
	dir := t.TempDir()
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o600))
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "-A"},
		{"-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "commit", "-q", "-m", "base"},
	} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		gotest.NoError(t, err, "git %v: %s", args, out)
	}
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nvar x = 1\n"), 0o600))
	return dir
}

func (s *CLIPluginHookPowerShellTestSuite) TestThePowerShellWrapper(t *gotest.T) {
	t.When("the PowerShell wrapper and the sh wrapper are handed the same event", func(w *gotest.T) {
		w.It("both write the same answer and start the same gotest", func(it *gotest.T) {
			cli := `{"hookSpecificOutput":{"hookEventName":"PreToolUse","additionalContext":"the CLI's note"}}`
			for sub, row := range gotest.Each(it, []struct {
				Desc, event, input string
				dir                func(*gotest.T) string
				stubs, env         []string
				withGit            bool
			}{
				{Desc: "no gotest to run", event: "pre-shell", input: shellEvent("go test ./..."), dir: func(t *gotest.T) string { return pinnedModule(t, false) }},
				{Desc: "a gotest that knows the hook command", event: "pre-shell", input: shellEvent("go test ./..."), dir: func(t *gotest.T) string { return pinnedModule(t, false) }, stubs: []string{"gotest"}},
				{Desc: "a gotest that does not", event: "pre-shell", input: shellEvent("go test ./..."), dir: func(t *gotest.T) string { return pinnedModule(t, false) }, stubs: []string{"gotest"}, env: []string{"STUB_HELP=old"}},
				{Desc: "the module's go tool gotest", event: "post-edit", input: `{"tool_input":{"file_path":"a_test.go"}}`, dir: func(t *gotest.T) string { return pinnedModule(t, true) }, stubs: []string{"go", "gotest"}},
				{Desc: "an edit of a file that is not a test", event: "post-edit", input: `{"tool_input":{"file_path":"a.go"}}`, dir: func(t *gotest.T) string { return pinnedModule(t, true) }, stubs: []string{"go", "gotest"}},
				{Desc: "a shell command that is not go test", event: "pre-shell", input: shellEvent("ls -la"), dir: func(t *gotest.T) string { return pinnedModule(t, false) }, stubs: []string{"gotest"}},
				{Desc: "a bare gotest", event: "pre-shell", input: shellEvent("FOO=1 gotest -v"), dir: func(t *gotest.T) string { return pinnedModule(t, true) }},
				{Desc: "a bare gotest the CLI notes too", event: "pre-shell", input: shellEvent("gotest ./... && go test ./..."), dir: func(t *gotest.T) string { return pinnedModule(t, true) }, stubs: []string{"gotest"}, env: []string{"STUB_ANSWER=" + cli}},
				{Desc: "go tool gotest", event: "pre-shell", input: shellEvent("go tool gotest ./..."), dir: func(t *gotest.T) string { return pinnedModule(t, true) }},
				{Desc: "the end of a turn with a changed Go file", event: "stop", input: `{"hook_event_name":"Stop"}`, dir: changedCheckout, stubs: []string{"gotest"}, withGit: true},
				{Desc: "the end of a turn outside a checkout", event: "stop", input: `{"hook_event_name":"Stop"}`, dir: func(t *gotest.T) string { return pinnedModule(t, false) }, stubs: []string{"gotest"}, withGit: true},
			}) {
				c := wrapperCall{dir: row.dir(sub), stubs: row.stubs, env: row.env, withGit: row.withGit}
				sh := s.wrappers.run(sub, "", c, row.event, row.input)
				ps := s.wrappers.run(sub, s.pwsh, c, row.event, row.input)
				gotest.Equal(sub, sh, ps)
			}
		})
	})
}
