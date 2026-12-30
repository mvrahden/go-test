package gotestrunner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/mvrahden/go-test/internal/protocol"
)

// ReviewIdentity describes the conditions under which one execution can
// stand beside another. Never serialize arguments or the values of build
// flags into a portable baseline. Package selection is the set of packages
// with suite wrappers, so a change to the rows themselves still compares.
type ReviewIdentity struct {
	Commit       string   `json:"commit"`
	Version      string   `json:"version"`
	GoVersion    string   `json:"goVersion"`
	BuildContext string   `json:"buildContext"`
	Flags        string   `json:"flags"`
	Short        bool     `json:"short"`
	Packages     []string `json:"packages"`
}

// ReviewRun is deliberately stricter than manual replay. A dirty head
// can be checked against today's input hashes, a baseline cannot.
func ReviewRun(m *protocol.Manifest, r *protocol.RunResult, base bool) (ReviewIdentity, string) {
	return reviewRun(m, r, base, false)
}

// RecordedReview also accepts a text run bound to a local projection.
// Text runs count behaviors only. A stream must always supply both tallies.
func RecordedReview(rec *protocol.RunRecord, base bool) (ReviewIdentity, string) {
	return reviewRun(&rec.Manifest, &rec.Result, base, rec.ReviewDigest != "")
}

func reviewRun(m *protocol.Manifest, r *protocol.RunResult, base, compact bool) (ReviewIdentity, string) {
	var id ReviewIdentity
	switch {
	case m == nil || r == nil || r.Behaviors == nil || len(r.Suites) == 0:
		return id, "no complete run with suite scope"
	case r.ExitCode != 0 || r.Tests != nil && r.Tests.Failed != 0 || r.Behaviors.Failed != 0 || r.Packages.Failed != 0:
		return id, "the run did not pass"
	case m.Version == "" || m.GoVersion == "" || m.BuildContext == "":
		return id, "unknown runner or build environment"
	case !fullRevision(m.Commit) || m.Dirty == nil:
		return id, "no full checkout revision"
	case base && *m.Dirty:
		return id, "the base checkout had uncommitted changes"
	case slices.ContainsFunc(m.Build, excludedReviewFlag):
		return id, "the run supplied a custom build tool or external inputs"
	case m.Changed != nil || slices.ContainsFunc(m.Args, excludedReviewFlag) || ExtractCountValue(m.Args) > 1 || SelectsTests(m.Args) || r.NotRun != nil && *r.NotRun != 0:
		return id, "the run was narrowed or repeated"
	}
	seen := map[[2]string]bool{}
	for _, s := range r.Suites {
		key := [2]string{s.Package, s.Test}
		if s.Package == "" || s.Test == "" || seen[key] || s.Status != protocol.ScopeComplete {
			return ReviewIdentity{}, "incomplete or ambiguous suite scope"
		}
		seen[key] = true
		id.Packages = append(id.Packages, s.Package)
	}
	if r.Tests == nil && !compact {
		return ReviewIdentity{}, "no complete case report available, try a summary run with the same flags"
	}
	slices.Sort(id.Packages)
	id.Packages = slices.Compact(id.Packages)
	id.Version, id.GoVersion, id.BuildContext = m.Version, m.GoVersion, m.BuildContext
	id.Commit, id.Short = m.Commit, ShortMode(m.Args)
	flags, _ := json.Marshal(append([]string{}, m.Build...))
	sum := sha256.Sum256(flags)
	id.Flags = hex.EncodeToString(sum[:])
	return id, ""
}

func fullRevision(s string) bool {
	if (len(s) != 40 && len(s) != 64) || strings.Trim(s, "0") == "" {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// Mismatch returns the first reason a candidate cannot supply the base
// for head. A branch's latest successful revision is never a substitute.
func (id *ReviewIdentity) Mismatch(commit string, head *ReviewIdentity) string {
	switch {
	case !fullRevision(commit) || id.Commit != commit:
		return "different base revision"
	case id.Version != head.Version:
		return "different gotest versions"
	case id.GoVersion != head.GoVersion || id.Flags != head.Flags:
		return "different Go versions or build flags"
	case id.BuildContext != head.BuildContext:
		return "different build environments"
	case id.Short != head.Short:
		return "different -short settings"
	case !slices.Equal(id.Packages, head.Packages):
		return "different package selections"
	}
	return ""
}

// A custom test argument can affect case selection without changing the
// build. There is no safe default for interpreting application flags.
func excludedReviewFlag(arg string) bool {
	name, _, _ := strings.Cut(arg, "=")
	switch name {
	case "-args", "--args", "--group", "--skip-group", "--changed", "--failed", "-bench", "-fuzz",
		"-toolexec", "-exec", "-overlay", "-modfile", "--toolexec", "--exec", "--overlay", "--modfile":
		return true
	}
	return false
}
