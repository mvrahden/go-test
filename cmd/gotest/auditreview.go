package main

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestaudit"
	"github.com/mvrahden/go-test/internal/gotestscenarios"
)

// review introduces the completed audit. A saved head record may be from
// another checkout, so only bind specifications for a live working tree.
func (a *auditArgs) review(d *gotestaudit.Document, head *gotestaudit.Record, configured []string) {
	r := gotestaudit.Summarize(d)
	d.Review = r
	if r.Run != "" && r.Package != "" {
		prefix := "go tool gotest"
		if cwd, err := os.Getwd(); err == nil && a.headFile == "" {
			if m := findModule(cwd); m != nil {
				prefix = m.command(cwd)
			}
		}
		if r.Rerun != "" {
			r.Rerun = prefix + strings.TrimPrefix(r.Rerun, "go tool gotest")
		} else {
			words := []string{prefix}
			for _, flag := range a.loadFlags {
				words = append(words, shellQuote(flag))
			}
			r.Rerun = strings.Join(append(words, "-run", shellQuote(r.Run), shellQuote(r.Package)), " ")
		}
	}
	if a.headFile != "" || (len(d.Behaviors)+len(d.HelperReviews) == 0 && !d.HasRuntimeChanges()) {
		return
	}
	for _, m := range head.ModuleDirs {
		specs, err := gotestscenarios.Load(m.Dir, m.Dir, configured)
		if err != nil {
			if len(configured) > 0 {
				d.Notes = append(d.Notes, "scenario links unavailable: "+err.Error())
			}
			continue
		}
		links := gotestaudit.RelatedScenarios(d, head, m.Path, specs)
		for i := range links {
			s := &links[i]
			s.URL = scenarioURL(filepath.Join(m.Dir, s.File), s.Line)
		}
		r.Scenarios = append(r.Scenarios, links...)
	}
}

// A job summary is not rendered in the repository's source tree. Point to
// the tested commit there and use report-relative links elsewhere.
func scenarioURL(file string, line int) string {
	file = filepath.ToSlash(file)
	u := url.URL{Path: "./" + file}
	workspace, server, repo, sha := os.Getenv("GITHUB_WORKSPACE"), os.Getenv("GITHUB_SERVER_URL"), os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_SHA")
	owner, name, _ := strings.Cut(repo, "/")
	validPart := func(s string) bool {
		return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, `/\`)
	}
	if workspace != "" && server != "" && validPart(owner) && validPart(name) && validPart(sha) {
		abs, err := filepath.Abs(file)
		rel, relErr := filepath.Rel(workspace, abs)
		base, parseErr := url.Parse(server)
		if err == nil && relErr == nil && filepath.IsLocal(rel) && parseErr == nil && base.Scheme == "https" && base.Host != "" {
			// Path holds decoded names. Let URL.String escape them exactly once,
			// including any literal percent escapes in a checkout's filenames.
			u = *base
			u.Path = path.Join(base.Path, owner, name, "blob", sha, filepath.ToSlash(rel))
			u.RawPath = ""
		}
	}
	u.Fragment = fmt.Sprintf("L%d", line)
	return u.String()
}
