// Package agentenv names the coding agent a process runs under, read from
// the environment the agent gives the commands it starts.
package agentenv

import (
	"os"
	"slices"
	"strings"
)

// EnvAgent is the variable an agent names itself in.
const EnvAgent = "AI_AGENT"

// Variable is a row of Table: the variable a tool sets for the commands it
// starts, the value that marks it ("" for any non-blank value) and the
// agent's name ("" for the value itself).
type Variable struct{ Env, Value, Name string }

// Table holds the variables that name an agent, in the order they are read.
// AI_AGENT names any agent but for a value Falsey holds. Codex sets
// CODEX_THREAD_ID on every command it runs, CODEX_CI only on some.
var Table = []Variable{
	{EnvAgent, "", ""},
	{"CLAUDECODE", "1", "claude-code"},
	{"CODEX_CI", "1", "codex"},
	{"CODEX_THREAD_ID", "", "codex"},
	{"GEMINI_CLI", "1", "gemini-cli"},
	{"COPILOT_CLI", "1", "copilot-cli"},
	{"COPILOT_AGENT", "1", "copilot"},
	{"OPENCODE", "1", "opencode"},
	{"CURSOR_AGENT", "", "cursor"},
	{"CLINE_ACTIVE", "true", "cline"},
}

// FalseyValues are the AI_AGENT values, in any case, that say there is no
// agent.
var FalseyValues = []string{"0", "false", "no", "off"}

// Falsey reports whether an AI_AGENT value says there is no agent.
func Falsey(v string) bool {
	return slices.Contains(FalseyValues, strings.ToLower(strings.TrimSpace(v)))
}

// Names lists the variables of Table.
func Names() []string {
	names := make([]string, len(Table))
	for i, r := range Table {
		names[i] = r.Env
	}
	return names
}

// match is the trimmed value of the first row getenv meets, with its row.
func match(getenv func(string) string) (string, int) {
	for i, r := range Table {
		v := strings.TrimSpace(getenv(r.Env))
		switch {
		case v == "":
		case r.Env == EnvAgent:
			if !Falsey(v) {
				return v, i
			}
		case r.Value == "" || v == r.Value:
			return v, i
		}
	}
	return "", -1
}

// Name is the agent of this process's environment; "" for none.
func Name() string { return Detect(os.Getenv) }

// Cause is the variable that names the agent getenv describes, as
// NAME=value; "" for none.
func Cause(getenv func(string) string) string {
	if v, i := match(getenv); i >= 0 {
		return Table[i].Env + "=" + v
	}
	return ""
}

// Detect is the agent getenv describes, by the first row of Table that
// matches; "" for none.
func Detect(getenv func(string) string) string {
	v, i := match(getenv)
	switch {
	case i < 0:
		return ""
	case Table[i].Name == "":
		return v
	}
	return Table[i].Name
}
