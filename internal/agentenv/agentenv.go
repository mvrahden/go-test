// Package agentenv names the coding agent a process runs under, read from
// the environment the agent gives the commands it starts.
package agentenv

import (
	"os"
	"strings"
)

// EnvAgent is the variable an agent names itself in.
const EnvAgent = "AI_AGENT"

// known are the variables a tool sets for the commands it starts, with the
// value that marks it and the name it is given. A value of "" matches any
// value but a blank one. Codex sets CODEX_THREAD_ID on every command it
// runs, CODEX_CI only on some.
var known = []struct{ env, value, name string }{
	{"CLAUDECODE", "1", "claude-code"},
	{"CODEX_CI", "1", "codex"},
	{"CODEX_THREAD_ID", "", "codex"},
}

// match is the value of the first known row getenv meets, with its row.
func match(getenv func(string) string) (string, int) {
	for i, k := range known {
		v := strings.TrimSpace(getenv(k.env))
		if v != "" && (k.value == "" || v == k.value) {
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
	if v := strings.TrimSpace(getenv(EnvAgent)); v != "" {
		return EnvAgent + "=" + v
	}
	if v, i := match(getenv); i >= 0 {
		return known[i].env + "=" + v
	}
	return ""
}

// Detect is the agent getenv describes: AI_AGENT when set, else the name a
// tool's own variable gives; "" for none.
func Detect(getenv func(string) string) string {
	if v := strings.TrimSpace(getenv(EnvAgent)); v != "" {
		return v
	}
	if _, i := match(getenv); i >= 0 {
		return known[i].name
	}
	return ""
}
