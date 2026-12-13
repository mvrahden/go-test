// Command stubgotest stands in for gotest, and for go running it as a tool,
// in the tests of the plugin's hook wrappers. Named go, it takes only
// "tool gotest". STUB_LOG names a file each call appends its arguments to;
// STUB_HELP=old makes it a gotest without the hook command; STUB_ANSWER is
// what it answers a hook event with, else it echoes the event.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	args := os.Args[1:]
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if name == "go" {
		if len(args) < 2 || args[0] != "tool" || args[1] != "gotest" {
			os.Exit(1)
		}
		args = args[2:]
	}
	if log := os.Getenv("STUB_LOG"); log != "" {
		f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // G304: the test's own log
		if err == nil {
			fmt.Fprintf(f, "%s %s\n", name, strings.Join(args, " "))
			_ = f.Close()
		}
	}
	switch {
	case len(args) == 2 && args[0] == "help" && args[1] == "hook":
		if os.Getenv("STUB_HELP") == "old" {
			fmt.Println("gotest — test suite runner for Go")
			return
		}
		fmt.Println("gotest hook — answer a coding agent's hook event")
	case len(args) == 2 && args[0] == "hook":
		in, _ := io.ReadAll(os.Stdin)
		if answer, ok := os.LookupEnv("STUB_ANSWER"); ok {
			fmt.Print(answer)
			return
		}
		fmt.Printf("answer to hook %s: %s\n", args[1], in)
	default:
		os.Exit(2)
	}
}
