package main_test

import (
	"strings"

	main "github.com/mvrahden/go-test/cmd/gotest"
	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// RecordStampTestSuite: what a run stamps on its record's packages, and
// which recorded verdicts --changed holds as current.
type RecordStampTestSuite struct{}

func (s *RecordStampTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

func (s *RecordStampTestSuite) TestStampingARecord(t *gotest.T) {
	t.It("gives each package the run's mode and marks the narrowed one", func(it *gotest.T) {
		rec := protocol.RunRecord{Packages: []protocol.PackageVerdict{{Package: "m/a", Verdict: "pass"}, {Package: "m/b", Verdict: "pass"}}}
		mode := protocol.VerdictMode{Policy: true, Short: true}
		main.ExportStampRecord(&rec, mode, func(pkg string) bool { return pkg == "m/b" }, false)
		a, b := rec.Packages[0], rec.Packages[1]
		gotest.NotZero(it, a.Mode)
		gotest.NotZero(it, b.Mode)
		gotest.Equal(it, mode, *a.Mode)
		gotest.Equal(it, mode, *b.Mode)
		gotest.NotSame(it, a.Mode, b.Mode)
		gotest.False(it, a.Narrowed)
		gotest.True(it, b.Narrowed)
	})
	// verdicts reads "pkg:verdict" words, a third field "n" marking one narrowed.
	verdicts := func(words string, mode *protocol.VerdictMode) []protocol.PackageVerdict {
		var out []protocol.PackageVerdict
		for _, w := range strings.Fields(words) {
			f := strings.Split(w, ":")
			out = append(out, protocol.PackageVerdict{Package: f[0], Verdict: f[1], Narrowed: len(f) > 2, Mode: mode})
		}
		return out
	}
	t.It("fails the packages a failure names and marks the passes of a failure no package explains", func(it *gotest.T) {
		for sub, r := range gotest.Each(it, []struct {
			Desc         string
			exit         int
			failed       string
			packages     string
			unattributed bool
			want         string
		}{
			{"a failure names a package", 1, "m/a", "m/a:pass m/b:pass", false, "m/a:fail m/b:pass"},
			{"exit 1 without a failure", 1, "", "m/a:pass m/b:pass m/c:skip", false, "m/a:pass:n m/b:pass:n m/c:skip"},
			{"exit 0 without a failure", 0, "", "m/a:pass", false, "m/a:pass"},
			{"an unattributed failure beside a failed package", 1, "m/a", "m/a:fail m/b:pass", true, "m/a:fail m/b:pass:n"},
			{"exit 0 with a failure listed", 0, "m/a", "m/a:pass", false, "m/a:fail"},
		}) {
			rec := protocol.RunRecord{Result: protocol.RunResult{ExitCode: r.exit}, Packages: verdicts(r.packages, nil)}
			if r.failed != "" {
				rec.Failed = []protocol.FailedUnit{{Package: r.failed, Test: "TestS/TestX"}}
			}
			main.ExportStampRecord(&rec, protocol.VerdictMode{}, nil, r.unattributed)
			gotest.Equal(sub, verdicts(r.want, &protocol.VerdictMode{}), rec.Packages)
		}
	})
}

func (s *RecordStampTestSuite) TestWhatChangedHoldsAsCurrent(t *gotest.T) {
	plain := &protocol.VerdictMode{}
	policy := &protocol.VerdictMode{Policy: true}
	short := &protocol.VerdictMode{Short: true}
	seen := &protocol.ObservedInputs{Files: map[string]string{"open a.sql": "d"}}
	blind := &protocol.ObservedInputs{Blind: "a program started"}
	same := func(*protocol.ObservedInputs) string { return "" }
	differs := func(*protocol.ObservedInputs) string { return "a.sql" }
	for sub, r := range gotest.Each(t, []struct { //nolint:gocritic // rangeValCopy: a table row
		Desc   string
		entry  protocol.PackageVerdict
		hash   string
		mode   protocol.VerdictMode
		now    func(*protocol.ObservedInputs) string
		held   bool
		why    int
		detail string
	}{
		{"same hash, plain mode, a plain run", protocol.PackageVerdict{InputHash: "h", Mode: plain, Inputs: seen}, "h", protocol.VerdictMode{}, same, true, main.ExportAgainNot, ""},
		{"another hash", protocol.PackageVerdict{InputHash: "h", Mode: plain, Inputs: seen}, "g", protocol.VerdictMode{}, same, false, main.ExportAgainNot, ""},
		{"no hash recorded", protocol.PackageVerdict{Mode: plain, Inputs: seen}, "h", protocol.VerdictMode{}, same, false, main.ExportAgainNot, ""},
		{"narrowed", protocol.PackageVerdict{InputHash: "h", Mode: plain, Narrowed: true, Inputs: seen}, "h", protocol.VerdictMode{}, same, false, main.ExportAgainNot, ""},
		{"no mode", protocol.PackageVerdict{InputHash: "h", Inputs: seen}, "h", protocol.VerdictMode{}, same, false, main.ExportAgainMode, ""},
		{"plain entry, a policy run", protocol.PackageVerdict{InputHash: "h", Mode: plain, Inputs: seen}, "h", protocol.VerdictMode{Policy: true}, same, false, main.ExportAgainMode, ""},
		{"short entry, a plain run", protocol.PackageVerdict{InputHash: "h", Mode: short, Inputs: seen}, "h", protocol.VerdictMode{}, same, false, main.ExportAgainMode, ""},
		{"policy entry, a plain run", protocol.PackageVerdict{InputHash: "h", Mode: policy, Inputs: seen}, "h", protocol.VerdictMode{}, same, true, main.ExportAgainNot, ""},
		{"no inputs", protocol.PackageVerdict{InputHash: "h", Mode: plain}, "h", protocol.VerdictMode{}, same, false, main.ExportAgainBlind, "the record keeps none"},
		{"blind inputs", protocol.PackageVerdict{InputHash: "h", Mode: plain, Inputs: blind}, "h", protocol.VerdictMode{}, same, false, main.ExportAgainBlind, "a program started"},
		{"an input that differs", protocol.PackageVerdict{InputHash: "h", Mode: plain, Inputs: seen}, "h", protocol.VerdictMode{}, differs, false, main.ExportAgainReadDiffs, "a.sql"},
		{"an input that differs, another hash", protocol.PackageVerdict{InputHash: "h", Mode: plain, Inputs: seen}, "g", protocol.VerdictMode{}, differs, false, main.ExportAgainNot, ""},
	}) {
		held, why, detail := main.ExportJudgeVerdict(&r.entry, r.hash, r.mode, r.now)
		gotest.Equal(sub, r.held, held)
		gotest.Equal(sub, r.why, why)
		gotest.Equal(sub, r.detail, detail)
	}
}

func (s *RecordStampTestSuite) TestWhatTheKeptVerdictsHold(t *gotest.T) {
	plain := &protocol.VerdictMode{}
	short := &protocol.VerdictMode{Short: true}
	seen := &protocol.ObservedInputs{Files: map[string]string{"open a.sql": "d"}}
	other := &protocol.ObservedInputs{Files: map[string]string{"open a.sql": "e"}}
	now := func(in *protocol.ObservedInputs) string {
		if in.Files["open a.sql"] != "d" {
			return "a.sql"
		}
		return ""
	}
	pass := func(mode *protocol.VerdictMode, in *protocol.ObservedInputs) gotestrunner.KeptVerdict {
		return gotestrunner.KeptVerdict{Verdict: "pass", Mode: mode, Inputs: in}
	}
	fail := gotestrunner.KeptVerdict{Verdict: "fail", Mode: plain, Inputs: seen}
	recordPass := protocol.PackageVerdict{Verdict: "pass", InputHash: "h", Mode: plain, Inputs: seen}
	recordFail := protocol.PackageVerdict{Verdict: "fail", InputHash: "h", Mode: plain, Inputs: seen}
	for sub, r := range gotest.Each(t, []struct { //nolint:gocritic // rangeValCopy: a table row
		Desc         string
		kept         []gotestrunner.KeptVerdict
		record       protocol.PackageVerdict
		held, failed bool
		why          int
	}{
		{"nothing kept, nothing recorded", nil, protocol.PackageVerdict{}, false, false, main.ExportAgainNot},
		{"nothing kept, the record's pass", nil, recordPass, true, false, main.ExportAgainNot},
		{"nothing kept, the record's failure", nil, recordFail, false, true, main.ExportAgainNot},
		{"a pass kept", []gotestrunner.KeptVerdict{pass(plain, seen)}, protocol.PackageVerdict{}, true, false, main.ExportAgainNot},
		{"a failure before a pass", []gotestrunner.KeptVerdict{fail, pass(plain, seen)}, recordPass, false, true, main.ExportAgainNot},
		{"a pass before a failure", []gotestrunner.KeptVerdict{pass(plain, seen), fail}, protocol.PackageVerdict{}, true, false, main.ExportAgainNot},
		{"a newer pass read otherwise, an older one as now", []gotestrunner.KeptVerdict{pass(plain, other), pass(plain, seen)}, protocol.PackageVerdict{}, true, false, main.ExportAgainNot},
		{"only a pass read otherwise", []gotestrunner.KeptVerdict{pass(plain, other)}, recordPass, false, false, main.ExportAgainReadDiffs},
		{"only a pass of another mode", []gotestrunner.KeptVerdict{pass(short, seen)}, protocol.PackageVerdict{}, false, false, main.ExportAgainMode},
		{"the record's failure beside a kept pass", []gotestrunner.KeptVerdict{pass(plain, seen)}, recordFail, false, true, main.ExportAgainNot},
	}) {
		held, failed, why, _ := main.ExportJudgeKept(r.kept, &r.record, "h", protocol.VerdictMode{}, now)
		gotest.Equal(sub, []bool{r.held, r.failed}, []bool{held, failed})
		gotest.Equal(sub, r.why, why)
	}
}

func (s *RecordStampTestSuite) TestWhatNarrowsARun(t *gotest.T) {
	for sub, r := range gotest.Each(t, []struct {
		Desc                          string
		args, groups                  []string
		failedOnly, changedFailedOnly map[string]string
		focused                       bool
		declares                      map[string]bool
		a, b                          bool
	}{
		{"no flags", nil, nil, nil, nil, false, nil, false, false},
		{"-count=0", []string{"-count=0", "./..."}, nil, nil, nil, false, nil, true, true},
		{"a group", nil, []string{"fast"}, nil, nil, false, nil, true, true},
		{"a focus", nil, nil, nil, nil, true, nil, true, true},
		{"a focus beside a package declaring no test", nil, nil, nil, nil, true, map[string]bool{"m/a": true}, true, false},
		{"--failed naming a method", nil, nil, map[string]string{"m/a": "^TestS$/^TestX$"}, nil, false, nil, true, true},
		{"--failed rerunning a package whole", nil, nil, map[string]string{"m/a": ""}, nil, false, nil, false, true},
		{"--changed --failed", nil, nil, nil, map[string]string{"m/a": "", "m/b": "^TestS$/^TestX$"}, false, nil, false, true},
	}) {
		narrowed := main.ExportNarrowedBy(r.args, r.groups, r.failedOnly, r.changedFailedOnly, r.focused, r.declares)
		gotest.Equal(sub, []bool{r.a, r.b}, []bool{narrowed("m/a"), narrowed("m/b")})
	}
}
