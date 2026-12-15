package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/mvrahden/go-test/internal/gotestgen"
	"github.com/mvrahden/go-test/internal/gotestscenarios"
	"github.com/mvrahden/go-test/internal/leftout"
	"github.com/mvrahden/go-test/internal/migrate"
)

// readLeftOut looks for the unbound scenarios of doc in the test files the
// build leaves out, loading their packages once per settings that hold them.
// It only adds to doc: what it cannot read it names there.
func readLeftOut(ctx context.Context, doc *gotestscenarios.Document, specs []gotestscenarios.Spec, root string, patterns, loadFlags []string) {
	c, err := leftout.ReadContext(ctx, loadFlags)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scenarios: the files this build leaves out were not read: %s\n", firstLine(strings.Split(err.Error(), "\n")))
		return
	}
	// A scenario binds to a When, so a file that spells none states none.
	for _, group := range bySettings(c.Find(testDirs(patterns), "When")) {
		needs := map[string][]leftout.Need{}
		for i := range group {
			needs[moduleFile(root, group[i].Path())] = group[i].Needs
		}
		loaded, why := loadUnder(&group[0].Settings, group, loadFlags)
		tree, notes := buildStaticSpec(loaded, nil)
		doc.AddLeftOut(specs, tree, root, needs)
		for _, n := range relativeNotes(root, notes) {
			if !slices.Contains(doc.Incomplete, n) {
				doc.Incomplete = append(doc.Incomplete, n)
			}
		}
		for i := range group {
			if reason, ok := why[group[i].Path()]; ok {
				doc.LeftOutUnread = append(doc.LeftOutUnread, gotestscenarios.UnreadFile{
					File:  moduleFile(root, group[i].Path()),
					Needs: group[i].Needs,
					Why:   relativeNotes(root, []string{reason})[0],
				})
			}
		}
	}
	slices.SortFunc(doc.LeftOutUnread, func(a, b gotestscenarios.UnreadFile) int { return strings.Compare(a.File, b.File) })
}

// testDirs are the directories the patterns name, those go lists no package
// for under this build included. A pattern that names none is the load's to
// report.
func testDirs(patterns []string) []string {
	var out []string
	for _, p := range patterns {
		dirs, err := migrate.PatternDirs(p)
		if err != nil {
			continue
		}
		for _, d := range dirs {
			if abs, err := filepath.Abs(d); err == nil && !slices.Contains(out, abs) {
				out = append(out, abs)
			}
		}
	}
	slices.Sort(out)
	return out
}

// bySettings groups files that the same settings hold, in a fixed order.
func bySettings(files []leftout.File) [][]leftout.File {
	groups := map[string][]leftout.File{}
	var keys []string
	for i := range files {
		key := files[i].Settings.Key()
		if groups[key] == nil {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], files[i])
	}
	slices.Sort(keys)
	out := make([][]leftout.File, len(keys))
	for i, key := range keys {
		out[i] = groups[key]
	}
	return out
}

// loadUnder loads the packages of files under s. why says of each file no
// load holds what kept it out.
func loadUnder(s *leftout.Settings, files []leftout.File, loadFlags []string) (loaded []*gotestgen.LoadResult, why map[string]string) {
	var dirs []string
	for i := range files {
		if !slices.Contains(dirs, files[i].Dir) {
			dirs = append(dirs, files[i].Dir)
		}
	}
	restore := setenv(s.Env)
	defer restore()
	loaded, broken, err := gotestgen.LoadPackages(dirs, append(slices.Clone(loadFlags), s.Flags...))

	held := map[string]bool{}
	for _, lr := range loaded {
		for _, pkg := range []*packages.Package{lr.Ptest, lr.Pxtest} {
			if pkg != nil {
				for _, f := range pkg.GoFiles {
					held[realPath(f)] = true
				}
			}
		}
	}
	why = map[string]string{}
	for i := range files {
		f := &files[i]
		if held[realPath(f.Path())] {
			continue
		}
		why[f.Path()] = "go leaves it out under " + strings.Join(append(slices.Clone(s.Env), s.Flags...), " ")
		if err != nil {
			why[f.Path()] = firstError([]string{err.Error()})
		}
		for k := range broken {
			if realPath(broken[k].Dir) == realPath(f.Dir) {
				why[f.Path()] = firstError(broken[k].Errors)
			}
		}
	}
	return loaded, why
}

// firstError is the first line of a report that is no "# package" heading.
func firstError(report []string) string {
	for _, line := range strings.Split(strings.Join(report, "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "# ") {
			return line
		}
	}
	return "it does not compile"
}

// setenv sets the variables for every go command a load starts, and returns
// what puts the old ones back.
func setenv(env []string) (restore func()) {
	var undo []func()
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		old, had := os.LookupEnv(name)
		_ = os.Setenv(name, value)
		undo = append(undo, func() {
			if had {
				_ = os.Setenv(name, old)
			} else {
				_ = os.Unsetenv(name)
			}
		})
	}
	return func() {
		for _, u := range undo {
			u()
		}
	}
}

func moduleFile(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}
