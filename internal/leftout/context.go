// Package leftout finds the test files a build leaves out for their build
// constraint, and the nearest settings of the go command that build each.
package leftout

import (
	"bytes"
	"context"
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Context is what the go command builds under: the platform, the tags and
// the toolchain's own tags.
type Context struct {
	build build.Context
	// experiment is GOEXPERIMENT as set, which a load's own adds to.
	experiment string
}

const contextFormat = `{{context.GOOS}}
{{context.GOARCH}}
{{context.CgoEnabled}}
{{context.Compiler}}
{{join context.BuildTags ","}}
{{join context.ToolTags ","}}
{{join context.ReleaseTags ","}}`

// ReadContext asks the go command what it builds under with buildFlags,
// GOFLAGS and the environment included.
func ReadContext(ctx context.Context, buildFlags []string) (*Context, error) {
	out, err := goOutput(ctx, append(append([]string{"list", "-f", contextFormat}, buildFlags...), "unsafe")...)
	if err != nil {
		return nil, err
	}
	f := strings.Split(strings.TrimRight(out, "\r\n"), "\n")
	if len(f) != 7 {
		return nil, fmt.Errorf("go list: %d settings, want 7", len(f))
	}
	for i := range f {
		f[i] = strings.TrimSuffix(f[i], "\r")
	}
	c := &Context{build: build.Default}
	c.build.GOOS, c.build.GOARCH, c.build.Compiler = f[0], f[1], f[3]
	c.build.CgoEnabled, _ = strconv.ParseBool(f[2])
	c.build.BuildTags, c.build.ToolTags, c.build.ReleaseTags = list(f[4]), list(f[5]), list(f[6])
	experiment, err := goOutput(ctx, "env", "GOEXPERIMENT")
	if err != nil {
		return nil, err
	}
	c.experiment = strings.TrimSpace(experiment)
	return c, nil
}

func goOutput(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", args...) //nolint:gosec // G204: the go tool with the command's own flags
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func list(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' })
}
