package agentenv_test

import (
	"github.com/mvrahden/go-test/internal/agentenv"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// AgentEnvTestSuite covers which agent an environment names.
type AgentEnvTestSuite struct{}

func (s *AgentEnvTestSuite) SuiteConfig() gotest.SuiteConfig {
	cfg := gotest.DefaultSuiteConfig()
	cfg.Parallel = true
	return cfg
}

func (s *AgentEnvTestSuite) TestDetect(t *gotest.T) {
	type row struct {
		Desc string
		env  map[string]string
		want string
	}
	for t, r := range gotest.Each(t, []row{
		{Desc: "no agent", env: map[string]string{}, want: ""},
		{Desc: "AI_AGENT names it", env: map[string]string{"AI_AGENT": "my-agent"}, want: "my-agent"},
		{Desc: "AI_AGENT wins over a tool's variable", env: map[string]string{"AI_AGENT": "my-agent", "CLAUDECODE": "1"}, want: "my-agent"},
		{Desc: "a blank AI_AGENT names none", env: map[string]string{"AI_AGENT": "  "}, want: ""},
		{Desc: "Claude Code", env: map[string]string{"CLAUDECODE": "1"}, want: "claude-code"},
		{Desc: "CLAUDECODE of another value", env: map[string]string{"CLAUDECODE": "0"}, want: ""},
		{Desc: "Codex's CI variable", env: map[string]string{"CODEX_CI": "1"}, want: "codex"},
		{Desc: "CODEX_CI of another value", env: map[string]string{"CODEX_CI": "0"}, want: ""},
		{Desc: "Codex's thread id", env: map[string]string{"CODEX_THREAD_ID": "0199a7e2-thread"}, want: "codex"},
		{Desc: "a blank CODEX_THREAD_ID names none", env: map[string]string{"CODEX_THREAD_ID": " "}, want: ""},
		{Desc: "CLAUDECODE wins over Codex's variables", env: map[string]string{"CLAUDECODE": "1", "CODEX_CI": "1", "CODEX_THREAD_ID": "t"}, want: "claude-code"},
		{Desc: "AI_AGENT wins over Codex's variables", env: map[string]string{"AI_AGENT": "my-agent", "CODEX_THREAD_ID": "t"}, want: "my-agent"},
		{Desc: "AI_AGENT=0 names none", env: map[string]string{"AI_AGENT": "0"}, want: ""},
		{Desc: "AI_AGENT of a falsey word in any case names none", env: map[string]string{"AI_AGENT": " Off "}, want: ""},
		{Desc: "AI_AGENT=false leaves a tool's variable to name it", env: map[string]string{"AI_AGENT": "false", "CLAUDECODE": "1"}, want: "claude-code"},
		{Desc: "AI_AGENT=no leaves a tool's variable to name it", env: map[string]string{"AI_AGENT": "NO", "GEMINI_CLI": "1"}, want: "gemini-cli"},
		{Desc: "an AI_AGENT that only starts with a falsey word names it", env: map[string]string{"AI_AGENT": "nobody"}, want: "nobody"},
		{Desc: "Gemini CLI", env: map[string]string{"GEMINI_CLI": "1"}, want: "gemini-cli"},
		{Desc: "Copilot CLI", env: map[string]string{"COPILOT_CLI": "1"}, want: "copilot-cli"},
		{Desc: "Copilot in VS Code", env: map[string]string{"COPILOT_AGENT": "1"}, want: "copilot"},
		{Desc: "opencode", env: map[string]string{"OPENCODE": "1"}, want: "opencode"},
		{Desc: "Cursor, of any value", env: map[string]string{"CURSOR_AGENT": "x"}, want: "cursor"},
		{Desc: "Cline", env: map[string]string{"CLINE_ACTIVE": "true"}, want: "cline"},
		{Desc: "CLINE_ACTIVE of another value", env: map[string]string{"CLINE_ACTIVE": "1"}, want: ""},
		{Desc: "GEMINI_CLI of another value", env: map[string]string{"GEMINI_CLI": "true"}, want: ""},
		{Desc: "the table's order: Codex before Gemini CLI", env: map[string]string{"GEMINI_CLI": "1", "CODEX_THREAD_ID": "t"}, want: "codex"},
		{Desc: "the table's order: Copilot CLI before Copilot", env: map[string]string{"COPILOT_AGENT": "1", "COPILOT_CLI": "1"}, want: "copilot-cli"},
		{Desc: "legacy AGENT names none", env: map[string]string{"AGENT": "amp", "CURSOR_TRACE_ID": "x", "TERM_PROGRAM": "vscode"}, want: ""},
	}) {
		got := agentenv.Detect(func(k string) string { return r.env[k] })
		gotest.Equal(t, r.want, got)
	}
}

func (s *AgentEnvTestSuite) TestCause(t *gotest.T) {
	type row struct {
		Desc string
		env  map[string]string
		want string
	}
	for t, r := range gotest.Each(t, []row{
		{Desc: "no agent", env: map[string]string{}, want: ""},
		{Desc: "AI_AGENT, as set", env: map[string]string{"AI_AGENT": "my-agent", "CLAUDECODE": "1"}, want: "AI_AGENT=my-agent"},
		{Desc: "Claude Code's variable", env: map[string]string{"CLAUDECODE": "1"}, want: "CLAUDECODE=1"},
		{Desc: "CLAUDECODE of another value", env: map[string]string{"CLAUDECODE": "0"}, want: ""},
		{Desc: "Codex's CI variable", env: map[string]string{"CODEX_CI": "1", "CODEX_THREAD_ID": "t"}, want: "CODEX_CI=1"},
		{Desc: "Codex's thread id, as set", env: map[string]string{"CODEX_THREAD_ID": " t-1 "}, want: "CODEX_THREAD_ID=t-1"},
		{Desc: "a blank CODEX_THREAD_ID names none", env: map[string]string{"CODEX_THREAD_ID": ""}, want: ""},
		{Desc: "a falsey AI_AGENT is passed over", env: map[string]string{"AI_AGENT": "0", "CURSOR_AGENT": "1"}, want: "CURSOR_AGENT=1"},
		{Desc: "a falsey AI_AGENT alone", env: map[string]string{"AI_AGENT": "0"}, want: ""},
	}) {
		gotest.Equal(t, r.want, agentenv.Cause(func(k string) string { return r.env[k] }))
	}
}
