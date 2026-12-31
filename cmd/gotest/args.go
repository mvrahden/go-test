package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/config"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/pkgpattern"
	"github.com/mvrahden/go-test/internal/protocol"
)

// Invocation carries the resolved state for a single CLI invocation.
type Invocation struct {
	Args   []string
	Config config.ProjectConfig
}

// TagArgs returns args with -tags prepended from config, if not already set.
func (inv Invocation) TagArgs() []string { //nolint:gocritic // hugeParam: stable API
	if inv.Config.Tags == "" {
		return inv.Args
	}
	if hasFlag(inv.Args, "-tags") {
		return inv.Args
	}
	return append([]string{"-tags=" + inv.Config.Tags}, inv.Args...)
}

// DefaultArgs returns args with tags and setup-timeout from config,
// each only if not already set via CLI flags.
func (inv Invocation) DefaultArgs() []string { //nolint:gocritic // hugeParam: stable API
	return inv.DefaultArgsFor(testAllowed)
}

// DefaultArgsFor is DefaultArgs for a command that takes the flags in
// allowed: a config duration whose flag the command lacks is left out.
func (inv Invocation) DefaultArgsFor(allowed map[string]bool) []string { //nolint:gocritic // hugeParam: stable API
	out := inv.TagArgs()
	if inv.Config.SetupTimeout != nil && allowed["--setup-timeout"] && !hasFlag(out, "--setup-timeout") {
		out = append([]string{"--setup-timeout=" + inv.Config.SetupTimeout.Duration().String()}, out...)
	}
	if inv.Config.Timeout != nil && allowed["--timeout"] && !hasFlag(out, "--timeout") {
		out = append([]string{"--timeout=" + inv.Config.Timeout.Duration().String()}, out...)
	}
	return out
}

// hasFlag reports whether the run was given the flag: the words after -args
// are the test binary's, and after a bare -- no gotest (--) flag is read,
// while go test flags still count.
func hasFlag(args []string, name string) bool {
	for _, arg := range args {
		if arg == "-args" || (arg == "--" && strings.HasPrefix(name, "--")) {
			return false
		}
		if arg == name || strings.HasPrefix(arg, name+"=") {
			return true
		}
	}
	return false
}

type ExecConfig struct {
	GoTestArgs      []string
	PackagePatterns []string
	SetupTimeout    time.Duration
	GlobalTimeout   time.Duration
	Debug           bool
	CI              bool
	// Focused marks a run some focused suite or method narrows; focusGate sets it.
	Focused         bool
	JSON            bool
	UpdateSnapshots bool
	NoCache         bool
	Parallel        int
	CompileParallel int
	HarvestSeeds    bool
	// Groups and SkipGroups are --group and --skip-group, each occurrence.
	Groups, SkipGroups []string
	Exact              []string
	// Events receives the run's go test -json event stream as it is
	// written; nil without --events-file.
	Events io.Writer
	// Control carries stop and force lines; nil without --control.
	Control io.Reader
	// Only is --failed's selection: each package's own -run, "" for all its
	// suites; nil without the flag.
	Only map[string]string
	// Changed is --changed: only the packages whose verdict the record does
	// not hold as current run. ChangedFailed is --failed beside it.
	Changed, ChangedFailed bool
	// Live writes a -json run's suite events as each suite process writes
	// them, not when it ends.
	Live bool
	// Agent renders a text run for a coding agent; nil for go test's text.
	Agent *gotestrunner.AgentOutput
	// Manifest opens a -json or agent run's stream and goes into the run's
	// record; nil leaves Run to make the -json run's own.
	Manifest *protocol.Manifest
}

// knownSubcommands is the set of recognized subcommands.
var knownSubcommands = map[string]bool{
	"discover":  true,
	"prepare":   true,
	"bench":     true,
	"fuzz":      true,
	"generate":  true,
	"scaffold":  true,
	"migrate":   true,
	"spec":      true,
	"summary":   true,
	"watch":     true,
	"clean":     true,
	"lint":      true,
	"audit":     true,
	"scenarios": true,
	"runs":      true,
	"refactor":  true,
	"skill":     true,
	"hook":      true,
	"version":   true,
	"help":      true,
}

// ParseSubcommand checks the first positional argument against known
// subcommands. If it matches, it is consumed and returned along with
// the remaining args. Otherwise, subcmd is empty and the full args
// slice is returned unchanged.
func ParseSubcommand(args []string) (subcmd string, remaining []string) {
	if len(args) == 0 {
		return "", nil
	}
	first := args[0]
	if knownSubcommands[first] {
		remaining = args[1:]
		if len(remaining) == 0 {
			remaining = nil
		}
		return first, remaining
	}
	return "", args
}

// SplitArgs classifies args into gotest flags and go test flags.
//
// gotest flags use --double-dash and are returned parsed: a boolean takes
// --name, --name=true or --name=false; a value flag takes --name=value or
// --name value, and one without a value is a usage error; the last occurrence
// wins. go test flags use -single-dash and are validated against their
// registry. A bare "--" is an escape hatch: everything after it goes to
// goTestArgs without validation, as does everything from "-args" on.
func SplitArgs(args []string, allowed map[string]bool) (own OwnFlags, goTestArgs []string, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]

		if arg == "--" {
			goTestArgs = append(goTestArgs, args[i+1:]...)
			return own, goTestArgs, nil
		}

		if arg == "-args" {
			goTestArgs = append(goTestArgs, args[i:]...)
			return own, goTestArgs, nil
		}

		if !strings.HasPrefix(arg, "-") {
			goTestArgs = append(goTestArgs, arg)
			continue
		}

		name, value, hasEquals := strings.Cut(arg, "=")

		if strings.HasPrefix(name, "--") {
			kind := gotestFlags[name]
			if kind == 0 {
				return OwnFlags{}, nil, fmt.Errorf("unknown flag: %s", name)
			}
			if !allowed[name] {
				return OwnFlags{}, nil, fmt.Errorf("flag %s is not valid for this subcommand", name)
			}
			switch kind {
			case BoolFlag:
				if !hasEquals {
					own.set(name, "true")
					continue
				}
				b, perr := strconv.ParseBool(value)
				if perr != nil {
					return OwnFlags{}, nil, fmt.Errorf("invalid boolean value %q for %s", value, name)
				}
				own.set(name, strconv.FormatBool(b))
			case ValueFlag:
				if hasEquals {
					own.set(name, value)
					continue
				}
				if i+1 >= len(args) {
					return OwnFlags{}, nil, fmt.Errorf("flag %s needs a value", name)
				}
				i++
				own.set(name, args[i])
			case ListFlag:
				if !hasEquals {
					if i+1 >= len(args) {
						return OwnFlags{}, nil, fmt.Errorf("flag %s needs a value", name)
					}
					i++
					value = args[i]
				}
				if value == "" {
					return OwnFlags{}, nil, fmt.Errorf("flag %s needs a value", name)
				}
				own.add(name, value)
			}
			continue
		}

		isValue, known := gotestrunner.IsGoTestFlag(name)
		if !known {
			return OwnFlags{}, nil, fmt.Errorf("unknown flag: %s", name)
		}
		goTestArgs = append(goTestArgs, arg)
		if !hasEquals && isValue && i+1 < len(args) {
			i++
			goTestArgs = append(goTestArgs, args[i])
		}
	}
	if err := gotestrunner.ValidateTestFlags(goTestArgs); err != nil {
		return OwnFlags{}, nil, err
	}
	return own, goTestArgs, nil
}

// ExtractPackagePatterns returns the package patterns in args as go test
// reads them: every positional argument that is not a flag's value, meta
// patterns (all, std, tool, work) and bare import paths (fmt) included.
// Without one, or for an empty one, it is the current directory. Go files
// are a usage error: go test builds them as an ad-hoc package, which has no
// suites to generate for.
func ExtractPackagePatterns(args []string) ([]string, error) {
	var patterns []string
	for _, i := range gotestrunner.PatternIndices(args, ownFlag) {
		patterns = append(patterns, args[i])
	}
	if len(patterns) == 0 {
		return []string{"."}, nil
	}
	if files := pkgpattern.Files(patterns); len(files) > 0 {
		return nil, fmt.Errorf("gotest takes packages, not files: %s", strings.Join(files, ", "))
	}
	return pkgpattern.Clean(patterns), nil
}

// ownFlag reports whether a gotest flag takes a value.
func ownFlag(name string) (isValue, known bool) {
	kind, ok := gotestFlags[name]
	return kind == ValueFlag, ok
}

// NormalizeTagsFlag spells --tags as go's -tags, so every subcommand reads
// it as the build flag it is. What follows "--" or "-args" is left alone.
func NormalizeTagsFlag(args []string) []string {
	if len(args) == 0 {
		return args
	}
	out := make([]string, 0, len(args))
	for i, arg := range args {
		if arg == "--" || arg == "-args" {
			return append(out, args[i:]...)
		}
		if arg == "--tags" || strings.HasPrefix(arg, "--tags=") {
			arg = arg[1:]
		}
		out = append(out, arg)
	}
	return out
}

func extractTagsFlag(args []string) (tags string, remaining []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if v, ok := strings.CutPrefix(arg, "-tags="); ok {
			tags = v
		} else if arg == "-tags" && i+1 < len(args) {
			tags = args[i+1]
			i++
		} else {
			remaining = append(remaining, arg)
		}
	}
	return tags, remaining
}
