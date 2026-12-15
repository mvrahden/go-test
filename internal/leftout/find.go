package leftout

import (
	"bytes"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/mvrahden/go-test/internal/about"
)

// File is a test file the build leaves out that other settings build.
type File struct {
	Dir, Name string
	Settings  Settings
	// Needs is what this build lacks to hold the file.
	Needs []Need
}

// Path is the file's path.
func (f *File) Path() string { return filepath.Join(f.Dir, f.Name) }

// Settings are flags and environment of the go command, to be given after
// the build's own.
type Settings struct{ Flags, Env []string }

// Key is the same for settings that build alike.
func (s *Settings) Key() string {
	return strings.Join(s.Flags, "\x00") + "\x01" + strings.Join(s.Env, "\x00")
}

// Need is one thing a build lacks to hold a file. Text says it to a reader.
type Need struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
	Text  string `json:"text"`
}

// maxToggles bounds the search: a constraint that names more tags is read
// by nobody's nearest settings.
const maxToggles = 10

// Find returns the test files of dirs that spell word and that c leaves
// out, with the nearest settings that build each. A file no settings build
// (//go:build ignore) is none, and one go cannot read is go's to report.
func (c *Context) Find(dirs []string, word string) []File {
	var out []File
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, "_test.go") || name[0] == '_' || name[0] == '.' || slices.Contains(about.GeneratedFileNames, name) {
				continue
			}
			src, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil || !bytes.Contains(src, []byte(word)) {
				continue
			}
			if f, ok := c.solve(dir, name, header(src)); ok {
				out = append(out, f)
			}
		}
	}
	return out
}

// header is src up to its package clause, nil when it has none.
func header(src []byte) []byte {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.PackageClauseOnly)
	if err != nil {
		return nil
	}
	return append(bytes.Clone(src[:fset.Position(f.Name.End()).Offset]), '\n')
}

// solve searches the settings nearest to c that build the file.
func (c *Context) solve(dir, name string, head []byte) (File, bool) {
	if head == nil {
		return File{}, false
	}
	if in, err := builds(&c.build, dir, name, head); in || err != nil {
		return File{}, false
	}
	toggles := c.toggles(head)
	if len(toggles) > maxToggles {
		return File{}, false
	}
	host := port{c.build.GOOS, c.build.GOARCH}
	for _, p := range nearest(host) {
		for _, set := range subsets(toggles) {
			if in, _ := builds(c.under(p, set), dir, name, head); !in {
				continue
			}
			f := File{Dir: dir, Name: name, Settings: c.settings(p, set)}
			for _, t := range set {
				f.Needs = append(f.Needs, t.need)
			}
			if p != host {
				var fits []port
				for _, q := range ports {
					if in, _ := builds(c.under(q, set), dir, name, head); in {
						fits = append(fits, q)
					}
				}
				f.Needs = append(f.Needs, platformNeeds(host, fits)...)
			}
			return f, true
		}
	}
	return File{}, false
}

// builds asks go/build whether a build under ctx holds the file.
func builds(ctx *build.Context, dir, name string, head []byte) (bool, error) {
	under := *ctx
	under.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(head)), nil }
	return under.MatchFile(dir, name)
}

type kind int

const (
	customTag  kind = iota // -tags
	instrument             // -race, -msan, -asan
	cgo                    // CGO_ENABLED
	release                // go1.N, newer than the toolchain
	experiment             // GOEXPERIMENT
	feature                // GOAMD64 and its like
)

// toggle is one setting a constraint names, turned from what it is.
type toggle struct {
	kind kind
	tag  string
	on   bool
	need Need
}

// toggles are the settings the file's constraints name that a build can
// change, the platform left out.
func (c *Context) toggles(head []byte) []toggle {
	var out []toggle
	seen := map[string]bool{}
	for line := range strings.Lines(string(head)) {
		line = strings.TrimSpace(line)
		if !constraint.IsGoBuild(line) && !constraint.IsPlusBuild(line) {
			continue
		}
		expr, err := constraint.Parse(line)
		if err != nil {
			continue
		}
		for _, tag := range tagsOf(expr) {
			if seen[tag] || platformTags[tag] {
				continue
			}
			seen[tag] = true
			if t, ok := c.toggle(tag); ok {
				out = append(out, t)
			}
		}
	}
	return out
}

func tagsOf(expr constraint.Expr) []string {
	switch x := expr.(type) {
	case *constraint.NotExpr:
		return tagsOf(x.X)
	case *constraint.AndExpr:
		return append(tagsOf(x.X), tagsOf(x.Y)...)
	case *constraint.OrExpr:
		return append(tagsOf(x.X), tagsOf(x.Y)...)
	case *constraint.TagExpr:
		return []string{x.Tag}
	}
	return nil
}

// archSettings are the variables that choose an architecture's features.
var archSettings = map[string]string{
	"386": "GO386", "amd64": "GOAMD64", "arm": "GOARM", "arm64": "GOARM64", "mips": "GOMIPS", "mipsle": "GOMIPS",
	"mips64": "GOMIPS64", "mips64le": "GOMIPS64", "ppc64": "GOPPC64", "ppc64le": "GOPPC64", "riscv64": "GORISCV64", "wasm": "GOWASM",
}

// toggle is the change of tag from what it is under c; false for one no
// setting changes.
func (c *Context) toggle(tag string) (toggle, bool) {
	has := slices.Contains(c.build.ToolTags, tag)
	if arch, level, ok := strings.Cut(tag, "."); ok {
		if name := archSettings[arch]; name != "" {
			return toggle{feature, tag, true, Need{"feature", tag, "needs " + name + "=" + level}}, !has
		}
	}
	if x, ok := strings.CutPrefix(tag, "goexperiment."); ok {
		if has {
			x = "no" + x
		}
		return toggle{experiment, tag, !has, Need{"experiment", x, "needs GOEXPERIMENT=" + x}}, true
	}
	if minor, ok := strings.CutPrefix(tag, "go1."); ok {
		if _, err := strconv.Atoi(minor); err == nil {
			return toggle{release, tag, true, Need{"go", "1." + minor, "needs Go 1." + minor}}, !slices.Contains(c.build.ReleaseTags, tag)
		}
	}
	switch tag {
	case "race", "msan", "asan":
		if has {
			return toggle{instrument, tag, false, Need{"flag-off", "-" + tag, "not with -" + tag}}, true
		}
		return toggle{instrument, tag, true, Need{"flag", "-" + tag, "needs -" + tag}}, true
	case "cgo":
		v := "1"
		if c.build.CgoEnabled {
			v = "0"
		}
		return toggle{cgo, tag, v == "1", Need{"cgo", v, "needs CGO_ENABLED=" + v}}, true
	}
	if slices.Contains(c.build.BuildTags, tag) {
		return toggle{customTag, tag, false, Need{"tag-off", tag, "needs " + tag + " off"}}, true
	}
	return toggle{customTag, tag, true, Need{"tag", tag, "behind " + tag}}, true
}

// subsets are the sets of toggles, fewest first; a tag is nearer than any
// other setting.
func subsets(toggles []toggle) [][]toggle {
	weight := func(m uint) int {
		w := bits.OnesCount(m)
		for i := range toggles {
			if m>>i&1 == 1 && toggles[i].kind != customTag {
				w += maxToggles
			}
		}
		return w
	}
	masks := make([]uint, 1<<len(toggles))
	for i := range masks {
		masks[i] = uint(i)
	}
	slices.SortStableFunc(masks, func(a, b uint) int { return weight(a) - weight(b) })
	out := make([][]toggle, len(masks))
	for i, m := range masks {
		for k, t := range toggles {
			if m>>k&1 == 1 {
				out[i] = append(out[i], t)
			}
		}
	}
	return out
}

// under is c's build context on p with set turned.
func (c *Context) under(p port, set []toggle) *build.Context {
	ctx := c.build
	ctx.BuildTags = slices.Clone(ctx.BuildTags)
	ctx.ToolTags = slices.Clone(ctx.ToolTags)
	ctx.ReleaseTags = slices.Clone(ctx.ReleaseTags)
	if p != (port{ctx.GOOS, ctx.GOARCH}) {
		// go turns cgo off for another platform, and its instrumentation
		// needs cgo.
		ctx.CgoEnabled = false
		ctx.ToolTags = slices.DeleteFunc(ctx.ToolTags, func(t string) bool {
			arch, _, dotted := strings.Cut(t, ".")
			return isInstrument(t) || dotted && arch != p.arch && archSettings[arch] != ""
		})
		ctx.GOOS, ctx.GOARCH = p.os, p.arch
	}
	turn := func(tags []string, t toggle) []string {
		if t.on {
			return append(tags, t.tag)
		}
		return slices.DeleteFunc(tags, func(s string) bool { return s == t.tag })
	}
	for _, t := range set {
		switch t.kind {
		case customTag:
			ctx.BuildTags = turn(ctx.BuildTags, t)
		case release:
			ctx.ReleaseTags = turn(ctx.ReleaseTags, t)
		case cgo:
			ctx.CgoEnabled = t.on
		case feature:
			if arch, _, _ := strings.Cut(t.tag, "."); arch == p.arch {
				ctx.ToolTags = turn(ctx.ToolTags, t)
			}
		default:
			ctx.ToolTags = turn(ctx.ToolTags, t)
		}
	}
	return &ctx
}

func isInstrument(tag string) bool { return tag == "race" || tag == "msan" || tag == "asan" }

// settings spells under for the go command. A newer release's tag is given
// as a build tag, which is enough to read the file.
func (c *Context) settings(p port, set []toggle) Settings {
	ctx := c.under(p, set)
	tags := slices.Clone(ctx.BuildTags)
	var s Settings
	if p != (port{c.build.GOOS, c.build.GOARCH}) {
		s.Env = append(s.Env, "GOOS="+p.os, "GOARCH="+p.arch)
	}
	if ctx.CgoEnabled != c.build.CgoEnabled {
		s.Env = append(s.Env, "CGO_ENABLED="+map[bool]string{true: "1", false: "0"}[ctx.CgoEnabled])
	}
	for _, tag := range []string{"race", "msan", "asan"} {
		was, is := slices.Contains(c.build.ToolTags, tag), slices.Contains(ctx.ToolTags, tag)
		if was != is {
			s.Flags = append(s.Flags, "-"+tag+"="+strconv.FormatBool(is))
		}
	}
	experiments := c.experiment
	for _, t := range set {
		switch t.kind {
		case release:
			tags = append(tags, t.tag)
		case experiment:
			experiments = strings.TrimPrefix(experiments+","+t.need.Value, ",")
		case feature:
			arch, level, _ := strings.Cut(t.tag, ".")
			s.Env = append(s.Env, archSettings[arch]+"="+level)
		}
	}
	if experiments != c.experiment {
		s.Env = append(s.Env, "GOEXPERIMENT="+experiments)
	}
	slices.Sort(tags)
	s.Flags = append(s.Flags, "-tags="+strings.Join(slices.Compact(tags), ","))
	return s
}
